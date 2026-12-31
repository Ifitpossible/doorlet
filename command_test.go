package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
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
	s := newCommands(folder, func(string) {})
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
		{onEach("true; false", "cmd /c exit 0; Get-Item missing"), "[exit code 1]"},
		{onEach("echo x >&2", `cmd /c "echo x>&2" 2>&1 | Out-Null; cmd /c "echo x>&2" 2>&1`), "[exit code 0]"},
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
	c, err := s.start(ctx, "echo first; sleep 2; echo second")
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
	// The last answer may have got lost, so it can be asked for again, for a while.
	if again, err := s.commandOutput(ctx, c.id); !strings.Contains(again, "again]\n[it was: "+brief(c.text)+"]\nsecond\n[exit code 0]") || err != nil {
		t.Errorf("again: %q, %v", again, err)
	}
	// An AI that got no answer must see that its command did run.
	s.known[c.id], s.last = &command{id: c.id, text: "a long one", done: make(chan struct{})}, s.last+1
	if got, err := s.commandOutput(ctx, ""); !strings.Contains(got, "id "+c.id+", running: ") || !strings.Contains(got, fmt.Sprintf("the last one had id %d and has ended", s.last)) || err != nil {
		t.Errorf("list: %q, %v", got, err)
	}
	delete(s.known, c.id)
	for range maxPast {
		s.last++
		s.finish(&command{id: strconv.Itoa(s.last), result: "exit code 0"})
	}
	s.finish(&command{id: "0", result: "stopped"}) // Began long ago, but ended last.
	if again, err := s.commandOutput(ctx, "0"); !strings.HasSuffix(again, "[stopped]") || err != nil {
		t.Errorf("forgot the newest: %q, %v", again, err)
	}
	if again, err := s.stopCommand(ctx, c.id); err == nil || again != "" || len(s.past) != maxPast {
		t.Errorf("kept too long: %q, %v, %d", again, err, len(s.past))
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
			c, err := s.start(ctx, onEach(
				`set -m; sh -c 'while :; do date >> beat; sleep 0.1; done' & wait`,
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
		if _, err := s.start(ctx, "sleep 60"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.start(ctx, "echo no"); err == nil || !strings.Contains(err.Error(), "id 8, running") {
		t.Error(err)
	}
	var c command
	for range 3 {
		_, _ = c.Write([]byte(strings.Repeat("x", maxOutput-1) + "\n"))
	}
	_, _ = c.Write([]byte("the end"))
	if got := c.unread(true); len(got) > maxOutput+100 || !strings.HasPrefix(got, "[earlier") || !strings.HasSuffix(got, "the end") {
		t.Errorf("%d bytes", len(got))
	}
}

func TestHalfCharacters(t *testing.T) {
	var c command
	word := []byte("你好")
	_, _ = c.Write(word[:4])
	first := c.unread(false)
	_, _ = c.Write(word[4:])
	if got := first + "|" + c.unread(false); got != "你|好" {
		t.Errorf("%q", got)
	}
	_, _ = c.Write(word[:2])
	if got := c.unread(false) + "|" + c.unread(true); got == "|" {
		t.Error("the last bytes were lost")
	}
	if runtime.GOOS == "windows" && localText("\xa4\xa4") == "中" { // Only where Big5 is the older encoding.
		_, _ = c.Write([]byte("\xa4\xa4\xa4\xe5")) // Ends like the start of a UTF-8 character.
		if got := c.unread(false); got != "中文" {
			t.Errorf("Big5: %q", got)
		}
	}
	_, _ = c.Write([]byte(strings.Repeat("好", maxOutput/3+10)))
	if got := c.unread(true); strings.Trim(strings.TrimPrefix(got, "[earlier output was dropped]\n"), "好") != "" {
		t.Error("cut inside a character")
	}
}

// Selecting text in a Windows console stops everything that prints.
func TestFrozenScreen(t *testing.T) {
	folder := t.TempDir()
	thaw, printing := make(chan struct{}), make(chan struct{}, 9)
	frozen := false
	s := newCommands(folder, func(string) {
		if frozen {
			printing <- struct{}{}
			<-thaw
		}
	})
	slow, err := s.start(ctx, "sleep 60")
	if err != nil {
		t.Fatal(err)
	}
	frozen = true
	answer := make(chan error)
	go func() {
		_, err := s.runCommand(ctx, "echo late > late.txt")
		answer <- err
	}()
	<-printing
	if got, err := s.report(ctx, slow, 0); err != nil || !strings.Contains(got, "still running") {
		t.Error(got, err)
	}
	start := time.Now()
	if !s.Stop() || time.Since(start) > 4*time.Second {
		t.Error("the end had to wait for the screen")
	}
	close(thaw)
	if err := <-answer; err == nil {
		t.Error("ran after the end")
	}
	if _, err := os.Stat(filepath.Join(folder, "late.txt")); err == nil {
		t.Error("ran after the end")
	}
}

func TestNobodyWaits(t *testing.T) {
	s, _ := testCommands(t)
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.start(gone, "echo no"); err == nil {
		t.Error("ran a command that nobody waits for")
	}
	if got, err := s.commandOutput(ctx, ""); !strings.HasPrefix(got, "[no commands are running") || err != nil {
		t.Error(got, err)
	}
	if _, err := s.start(ctx, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.commandOutput(ctx, "\n"); got != `id 2, running: "sleep 60"` {
		t.Error(got)
	}
}

// The commands in the guide, run as an AI would copy them.
func TestGuideWorksAsWritten(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || strings.Contains(strings.ToLower(bash), "system32") {
		t.Skip("needs bash") // That one starts WSL, another computer in a way.
	}
	s, _ := testCommands(t)
	gate := newGate(time.Hour, time.Now)
	server := httptest.NewServer(newHandler(s.service(), gate, func(string) {}))
	defer server.Close()
	text := guide(strings.TrimPrefix(server.URL, "http://"))
	block := func(from, to string) string {
		_, rest, ok := strings.Cut(text, from)
		inside, _, ok2 := strings.Cut(rest, to)
		if !ok || !ok2 {
			t.Fatalf("no %q in the guide", from)
		}
		lines := strings.Split(from+inside+to, "\n")
		for i := range lines {
			lines[i] = strings.TrimPrefix(lines[i], "   ")
		}
		return strings.Join(lines, "\n") + "\n"
	}
	away := t.TempDir()
	run := func(script string) string {
		program := exec.Command(bash, "-c", script)
		program.Dir = away
		output, err := program.CombinedOutput()
		if err != nil {
			t.Errorf("%v: %s\n%s", err, script, output)
		}
		return string(output)
	}
	token := func() string { data, _ := os.ReadFile(filepath.Join(away, "doorlet.auth")); return string(data) }
	paired := run(strings.Replace(block("umask 077", `echo "number: $N"`), "code=CODE", "code="+gate.Code, 1))
	if !strings.HasPrefix(token(), "Authorization: Bearer ") || strings.Contains(paired, "Bearer") || !strings.HasPrefix(paired, "number: ") {
		t.Fatalf("%q", paired)
	}
	gate.Approve(strings.TrimPrefix(paired, "number: "))
	use := block("curl -sS -m 40 "+server.URL+"/tools", "   EOF")
	got := run(strings.Replace(strings.Replace(use, "/tool/NAME", "/tool/run_command", 1), "ARGUMENT", "echo works", 1))
	if !strings.Contains(got, "/tool/run_command") || !strings.HasSuffix(got, "\nworks\n[exit code 0]\n") {
		t.Errorf("%q", got)
	}

	// A second computer in the same chat, with the file name that the guide proposes.
	if !strings.Contains(text, "Error 400 means") {
		t.Error("the guide does not explain error 400")
	}
	if !strings.Contains(text, "doorlet-2.auth") {
		t.Fatal("the guide has no file name for a second computer")
	}
	first := token()
	gate2 := newGate(time.Hour, time.Now)
	server2 := httptest.NewServer(newHandler(s.service(), gate2, func(string) {}))
	defer server2.Close()
	second := strings.NewReplacer(server.URL, server2.URL, "doorlet.auth", "doorlet-2.auth", "code=CODE", "code="+gate2.Code, "/tool/NAME", "/tool/run_command", "ARGUMENT", "echo second")
	gate2.Approve(strings.TrimPrefix(run(second.Replace(block("umask 077", `echo "number: $N"`))), "number: "))
	if got := run(second.Replace(use)); !strings.HasSuffix(got, "\nsecond\n[exit code 0]\n") || token() != first {
		t.Errorf("%q", got)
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
	s := newCommands(t.TempDir(), func(text string) {
		if strings.HasPrefix(text, "run") {
			shown += text + "\n"
		}
	})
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
	if !strings.Contains(text, "curl -sSf "+server.URL+"/pair") {
		t.Error("the guide has the wrong address")
	}
	for _, secret := range []string{gate.Code, folder, userName(), runtime.GOARCH} {
		if strings.Contains(text, secret) {
			t.Errorf("the public page shows %q", secret)
		}
	}
	t.Setenv("DOORLET_SESSION", filepath.Join(t.TempDir(), "session.json"))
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
	// An answer that got lost on its way.
	if again, err := s.commandOutput(ctx, "1"); err != nil || !strings.HasPrefix(again, "[it has ended") || !strings.HasSuffix(again, "\n[exit code 0]") {
		t.Errorf("%q %v", again, err)
	}
	// The address changed: the same token goes to the new one.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, r.Header.Get("Authorization")[:7], http.StatusBadRequest)
	}))
	defer other.Close()
	if err := moved("http://example.com"); err == nil {
		t.Error("the token would go over plain http")
	}
	if err := moved(other.URL); err != nil {
		t.Error(err)
	}
	if err := call("command_output", "1", nil); err == nil || err.Error() != "Bearer" {
		t.Error(err)
	}
	if err := moved(server.URL); err != nil {
		t.Error(err)
	}
	folderOnly, _ := testFolder(t)
	plainFolder := httptest.NewRecorder()
	open := newGate(time.Hour, time.Now)
	token := open.Pair(open.Code, "123456")
	open.Approve("123456")
	request := httptest.NewRequest("POST", "/tool/read_file", strings.NewReader("docs/note.txt\r\n")) // As the guide does it.
	request.Header.Set("Authorization", "Bearer "+token)
	newHandler(folderOnly.service(func(string) {}), open, func(string) {}).ServeHTTP(plainFolder, request)
	if plainFolder.Code != 200 || plainFolder.Body.String() != "Hello World\n\n" {
		t.Errorf("%d %q", plainFolder.Code, plainFolder.Body)
	}
	if err := call("read_file", "x", nil); err == nil || !strings.Contains(err.Error(), "Unknown tool") {
		t.Error("folder tools must not be mixed with commands:", err)
	}
}
