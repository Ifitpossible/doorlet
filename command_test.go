package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// onEach picks the command for the system that runs the test.
func onEach(unix, windows string) string {
	if runtime.GOOS == "windows" {
		return windows
	}
	return unix
}

func testCommands(t *testing.T) (*Commands, string) {
	folder := t.TempDir()
	s := newCommands(folder, func(text string) { t.Log(text) })
	t.Cleanup(func() {
		if !s.Stop() {
			t.Error("a command stayed")
		}
	})
	return s, folder
}

func TestCommandResults(t *testing.T) {
	s, folder := testCommands(t)
	if err := os.WriteFile(filepath.Join(folder, "here.txt"), []byte("found me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ command, want string }{
		{"echo hello", "hello\n[exit code 0]"},
		{"cat here.txt", "found me\n[exit code 0]"},
		{onEach("exit 3", "cmd /c exit 3"), "[exit code 3]"},
		{onEach("ls missing", "Get-Item missing"), "[exit code " + onEach(map[bool]string{true: "1", false: "2"}[runtime.GOOS == "darwin"], "1") + "]"},
		{"echo one\necho two # a comment", "one\ntwo\n[exit code 0]"},
		{`echo "it's a \"quote\""`, onEach(`it's a "quote"`, "") + "\n[exit code 0]"},
		{onEach(`printf '\033[31mred\033[0m\r\n'`, `[Console]::Write([char]27 + "[31mred" + [char]27 + "[0m")`), "red\n[exit code 0]"},
		{"echo 你好", "你好\n[exit code 0]"},
		{onEach("cat", "[Console]::In.ReadToEnd()"), "[exit code 0]"}, // No keyboard, so this must not wait.
	} {
		if runtime.GOOS == "windows" && strings.HasPrefix(c.command, `echo "it's`) {
			c.command, c.want = `echo 'say "hi"' "it's"`, "say \"hi\"\nit's\n[exit code 0]"
		}
		got, err := s.runCommand(ctx, c.command)
		if err != nil || !strings.HasSuffix(got, c.want) {
			t.Errorf("%s: %q, %v; want %q", c.command, got, err, c.want)
		}
	}
	if _, err := s.runCommand(ctx, " \n"); err == nil {
		t.Error("ran an empty command")
	}
	if len(s.known) != 0 {
		t.Errorf("%d commands were kept", len(s.known))
	}
}

func TestSlowCommand(t *testing.T) {
	s, _ := testCommands(t)
	c, err := s.start("echo first; sleep 2; echo second")
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		c.mu.Lock()
		arrived := len(c.output) > 0
		c.mu.Unlock()
		if arrived || time.Now().After(deadline) {
			break
		}
	}
	got, _ := s.report(ctx, c, 0)
	if !strings.HasPrefix(got, "first\n") || !strings.Contains(got, "still running") {
		t.Errorf("early: %q", got)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.commandOutput(gone, c.id); err == nil {
		t.Error("answered nobody")
	}
	if got, err = s.commandOutput(ctx, "#"+c.id); got != "second\n[exit code 0]" || err != nil {
		t.Errorf("late: %q, %v", got, err)
	}
	if _, err := s.commandOutput(ctx, c.id); err == nil {
		t.Error("reported the end twice")
	}
}

// A command, or the end of the session, must take grandchildren along.
func TestStopTakesEverythingAlong(t *testing.T) {
	for name, stop := range map[string]func(*Commands, *command){
		"stop_command": func(s *Commands, c *command) {
			if got, err := s.stopCommand(ctx, c.id); !strings.HasSuffix(got, "[stopped]") || err != nil {
				t.Errorf("%q, %v", got, err)
			}
		},
		"end of the session": func(s *Commands, _ *command) {
			if !s.Stop() {
				t.Error("not stopped in time")
			}
			if _, err := s.runCommand(ctx, "echo late"); err == nil {
				t.Error("ran after the end")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, folder := testCommands(t)
			beat := filepath.Join(folder, "beat")
			c, err := s.start(onEach(
				`sh -c 'while :; do date >> beat; sleep 0.1; done' & wait`,
				`powershell -NoProfile -Command "while (1) { Add-Content beat x; Start-Sleep -Milliseconds 100 }"`))
			if err != nil {
				t.Fatal(err)
			}
			size := func() int64 {
				info, err := os.Stat(beat)
				if err != nil {
					return 0
				}
				return info.Size()
			}
			for deadline := time.Now().Add(20 * time.Second); size() == 0; time.Sleep(50 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the grandchild never started")
				}
			}
			stop(s, c)
			before := size()
			time.Sleep(500 * time.Millisecond)
			if size() != before {
				t.Error("the grandchild stayed")
			}
		})
	}
}

func TestBackgroundEndsWithItsCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a Unix shell")
	}
	s, _ := testCommands(t)
	start := time.Now()
	got, err := s.runCommand(ctx, "sleep 60 & echo $!")
	if err != nil || !strings.HasSuffix(got, "[exit code 0]") || time.Since(start) > 10*time.Second {
		t.Fatalf("%q, %v, %s", got, err, time.Since(start))
	}
	pid := strings.Split(got, "\n")[0]
	if got, _ := s.runCommand(ctx, "sleep 0.2; kill -0 "+pid); strings.HasSuffix(got, "[exit code 0]") {
		t.Error("sleep stayed")
	}
}

func TestTooManyCommandsAndTooMuchOutput(t *testing.T) {
	s, _ := testCommands(t)
	for range maxCommands {
		if _, err := s.start("sleep 60"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.start("echo no"); err == nil || !strings.Contains(err.Error(), "1, 2, 3") {
		t.Error(err)
	}
	var c command
	for range 3 {
		_, _ = c.Write([]byte(strings.Repeat("x", maxOutput-1) + "\n"))
	}
	_, _ = c.Write([]byte("the end"))
	if got := c.unread(); len(got) > maxOutput+100 || !strings.HasPrefix(got, "[earlier") || !strings.HasSuffix(got, "the end") {
		t.Errorf("%d bytes", len(got))
	}
}

func TestPlain(t *testing.T) {
	if got := plain([]byte("a\r\n10%\r20%\r\n\x1b]0;title\x07b\x1b[1;31mc\x1b[0m\u202e")); got != "a\n10%\n20%\nbc\ufffd" {
		t.Errorf("%q", got)
	}
	if got := plain([]byte("ok\nbad \xff\xfe\nok")); !strings.HasPrefix(got, "ok\nbad ") || !strings.HasSuffix(got, "\nok") {
		t.Errorf("%q", got)
	}
}

func TestScreenShowsTheWholeCommand(t *testing.T) {
	var shown string
	s := newCommands(t.TempDir(), func(text string) { shown += text + "\n" })
	defer s.Stop()
	_, _ = s.runCommand(ctx, "echo "+strings.Repeat("a", 3000)+"\necho \x1b[2Jlast")
	if !strings.Contains(shown, strings.Repeat("a", 3000)) || !strings.Contains(shown, "last") || strings.Contains(shown, "\x1b") {
		t.Errorf("%q", shown)
	}
}

// What an AI with only curl does.
func TestPlainSide(t *testing.T) {
	s, folder := testCommands(t)
	gate := newGate(time.Hour, time.Now)
	server := httptest.NewServer(newHandler(s.service(), gate, func(string) {}))
	defer server.Close()
	reply, err := http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(reply.Body)
	reply.Body.Close()
	text := string(page)
	if !strings.Contains(text, "curl -sS "+server.URL+"/pair") {
		t.Error("the guide has the wrong address")
	}
	for _, secret := range []string{gate.Code, folder, userName(), runtime.GOARCH} {
		if strings.Contains(text, secret) {
			t.Errorf("the public page shows %q", secret)
		}
	}
	t.Setenv("POCKETLINK_SESSION", filepath.Join(t.TempDir(), "session.json"))
	if err := pair(server.URL, strings.NewReader(gate.Code+"\n")); err != nil {
		t.Fatal(err)
	}
	if err := call("run_command", "echo early", nil); err == nil || !strings.Contains(err.Error(), "waiting") {
		t.Error("before the number:", err)
	}
	gate.Approve(gate.number)
	if err := call("run_command", "-", strings.NewReader("echo works > made.txt")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "made.txt")); err != nil {
		t.Error(err)
	}
	if err := call("command_output", "99", nil); err == nil || !strings.Contains(err.Error(), "No command") {
		t.Error(err)
	}
	if err := call("read_file", "x", nil); err == nil || !strings.Contains(err.Error(), "Unknown tool") {
		t.Error("folder tools must not be mixed with commands:", err)
	}
}
