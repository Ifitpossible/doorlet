package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

var ctx = context.Background()

func testFolder(t *testing.T) (*Folder, string) {
	top := t.TempDir()
	for name, text := range map[string]string{
		"shared/docs/note.txt": "Hello World\n", "shared/.env": "hidden hello",
		"shared/server.pem": "pem hello", "outside.txt": "outside hello",
		"shared/密碼.txt": "chinese hello", "shared/api_key.txt": "key hello", "shared/prod.env.local": "env hello",
	} {
		file := filepath.Join(top, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	folder, err := openFolder(filepath.Join(top, "shared"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { folder.root.Close() })
	return folder, top
}

func TestReadsListsAndSearches(t *testing.T) {
	folder, _ := testFolder(t)
	check := func(got string, err error, want string) {
		t.Helper()
		if err != nil || got != want {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
	got, err := folder.readFile(ctx, "docs/note.txt")
	check(got, err, "Hello World\n")
	got, err = folder.listFiles(ctx, "")
	check(got, err, "docs/\n")
	got, err = folder.searchText(ctx, "hello")
	check(got, err, "docs/note.txt:1: Hello World")
}

func TestRefusesEscapesAndSecrets(t *testing.T) {
	folder, top := testFolder(t)
	if runtime.GOOS != "windows" { // Links need extra rights there.
		for link, to := range map[string]string{"link.txt": top + "/outside.txt", "innocent.txt": ".env", "up": top} {
			if err := os.Symlink(to, filepath.Join(folder.Path, link)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range []string{
		"../outside.txt", filepath.Join(top, "outside.txt"), "link.txt", "innocent.txt", "up/outside.txt", ".env",
		"server.pem", "密碼.txt", "api_key.txt", "prod.env.local", "docs/../.env", "docs/../../outside.txt", "a\x00b", "missing", "docs", "", "docs/note.txt/x",
		`..\outside.txt`, `docs\..\.env`, "ENV~1", "docs/note.txt:stream", "docs/note.txt::$DATA", "docs/note.txt.", "docs/note.txt ",
	} {
		if text, err := folder.readFile(ctx, name); err == nil {
			t.Errorf("read %q: %q", name, text)
		}
	}
	if found, _ := folder.searchText(ctx, "hello"); found != "docs/note.txt:1: Hello World" {
		t.Errorf("search found %q", found)
	}
}

func TestRefusesHomeAndAbove(t *testing.T) {
	home := filepath.Join(t.TempDir(), "me")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{home, filepath.Dir(home), filepath.VolumeName(home) + string(filepath.Separator)} {
		if _, err := openFolder(name); err == nil {
			t.Errorf("shared %q", name)
		}
	}
}

func TestRefusesOtherBroadPlaces(t *testing.T) {
	top := t.TempDir()
	hidden := filepath.Join(top, ".ssh", "keys")
	if err := os.MkdirAll(hidden, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range append(append(systemFolders(), privateFolders(top)...), hidden, filepath.Dir(hidden)) {
		if _, err := os.Stat(name); err != nil {
			continue
		}
		if _, err := openFolder(name); err == nil {
			t.Errorf("shared %q", name)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	// A home folder that is a link must also protect the folders above its target.
	real := filepath.Join(top, "data", "me")
	link := filepath.Join(top, "home")
	if err := errors.Join(os.MkdirAll(real, 0o700), os.Symlink(real, link)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", link)
	for _, name := range []string{link, real, filepath.Dir(real)} {
		if _, err := openFolder(name); err == nil {
			t.Errorf("shared %q", name)
		}
	}
	t.Setenv("HOME", "")
	if _, err := openFolder(real); err == nil {
		t.Error("shared without knowing the home folder")
	}
}

func TestJunctionsAndAppData(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows has these")
	}
	top := t.TempDir()
	hidden := filepath.Join(top, ".hidden")
	link := filepath.Join(top, "innocent")
	if err := os.Mkdir(hidden, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, hidden).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, name := range []string{link, os.Getenv("LOCALAPPDATA"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft"), os.TempDir()} {
		if _, err := openFolder(name); err == nil {
			t.Errorf("shared %q", name)
		}
	}
}

func TestLogShowsTheName(t *testing.T) {
	folder, _ := testFolder(t)
	var logged string
	request := rpcRequest{ID: []byte("1"), Method: "tools/call"}
	request.Params.Name = "read_file"
	request.Params.Arguments = []byte(`{"path":"` + strings.Repeat("./", 500) + `docs/note.txt"}`)
	answer(ctx, folder.service(func(text string) { logged += text }), request)
	if logged != `read_file "docs/note.txt"` {
		t.Error(logged)
	}
}

func TestReadChecksWhatItOpened(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need extra rights")
	}
	folder, _ := testFolder(t)
	// As if a local program swapped the file after find() looked at it.
	if err := os.Symlink(".env", filepath.Join(folder.Path, "swapped")); err != nil {
		t.Fatal(err)
	}
	if data, err := folder.read("swapped"); err == nil {
		t.Errorf("read %q", data)
	}
}

func TestNamesCannotForgeLines(t *testing.T) {
	if got := display("a\nfake.txt"); got != `"a\nfake.txt"` {
		t.Error(got)
	}
	if got := display("筆記 1.txt"); got != "筆記 1.txt" {
		t.Error(got)
	}
	if got := clean("a\x1b]52;c;x\a\r\u009b\u202eb\n\t👩‍💻"); strings.ContainsAny(got, "\x1b\a\r\u009b\u202e") || !strings.HasSuffix(got, "b\n\t👩‍💻") {
		t.Errorf("%q", got)
	}
}

func TestSearchStops(t *testing.T) {
	folder, _ := testFolder(t)
	done, cancel := context.WithCancel(ctx)
	cancel()
	if got, _ := folder.searchText(done, "hello"); !strings.Contains(got, "stopped") {
		t.Error(got)
	}
}

func TestGate(t *testing.T) {
	now := time.Now()
	fresh := func() *Gate { return newGate(time.Hour, func() time.Time { return now }) }
	open := func(g *Gate, token string) bool {
		known, stage := g.Check("Bearer " + token)
		return known && stage == paired
	}

	gate := fresh()
	if open(gate, "") || gate.Approve("123456") != waitingForCode {
		t.Error("open before pairing")
	}
	for range 100 { // Wrong guesses must not use up the code.
		if gate.Pair("WRONG", "123456") != "" {
			t.Fatal("a wrong code worked")
		}
	}
	if gate.Pair(gate.Code, "12345") != "" || gate.Pair(gate.Code, "12345x") != "" {
		t.Error("a bad number was taken")
	}
	token := gate.Pair(strings.ToLower(strings.ReplaceAll(gate.Code, "-", " ")), "123456")
	if token == "" || open(gate, token) {
		t.Error("the right code must give a token that is not open yet")
	}
	if gate.Pair(gate.Code, "123456") != "" {
		t.Error("the code worked twice")
	}
	if gate.Approve("y") != waitingForNumber || gate.Approve(" 123 456 ") != paired || !open(gate, token) {
		t.Error("the right number was refused")
	}
	now = now.Add(time.Hour)
	if open(gate, token) || gate.Stage() != ended {
		t.Error("the session did not end")
	}

	gate = fresh()
	token = gate.Pair(gate.Code, "123456")
	for range numberTries {
		gate.Approve("654321")
	}
	if gate.Approve("123456") != ended || open(gate, token) {
		t.Error("wrong numbers did not end it")
	}

	gate = fresh()
	now = now.Add(codeLasts)
	if gate.Pair(gate.Code, "123456") != "" {
		t.Error("the code did not expire")
	}

	gate = fresh()
	gate.Pair(gate.Code, "123456")
	now = now.Add(approvalLasts)
	if gate.Approve("123456") != ended {
		t.Error("the question did not expire")
	}
}

func TestSleepingLaptop(t *testing.T) {
	start := time.Now()
	now := start
	gate := newGate(time.Hour, func() time.Time { return now })
	now = start.Round(0).Add(codeLasts) // Only the wall clock moved.
	if gate.Stage() != ended {
		t.Error("sleep stretched the time limit")
	}
}

func TestOneCodeOneToken(t *testing.T) {
	gate := newGate(time.Hour, time.Now)
	tokens := make(chan string, 50)
	for range cap(tokens) {
		go func() { tokens <- gate.Pair(gate.Code, "123456") }()
	}
	count := 0
	for range cap(tokens) {
		if <-tokens != "" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%d tokens", count)
	}
}

func TestWatch(t *testing.T) {
	for _, c := range []struct {
		name, typed, want string
	}{
		{"right number", "123456", "you stopped it"}, {"wrong numbers", "y|y|y", "wrong"}, {"input ended", "", "nobody can type"},
	} {
		gate := newGate(time.Hour, time.Now)
		lines, stop := make(chan string), make(chan string, 1)
		ctx, cancel := context.WithCancel(ctx)
		tunnel := &Tunnel{Closed: make(chan struct{})}
		go func() { stop <- watch(ctx, gate, lines, &tunnel, nil, "read", func(string) {}) }()
		if c.typed == "" {
			close(lines)
		} else {
			lines <- "123456" // Typed before the question: must not count.
			token := gate.Pair(gate.Code, "123456")
			time.Sleep(50 * time.Millisecond)
			if known, stage := gate.Check("Bearer " + token); !known || stage != waitingForNumber {
				t.Error("an early line counted")
			}
			for _, line := range strings.Split(c.typed, "|") {
				lines <- line
			}
			if c.want == "you stopped it" {
				time.Sleep(50 * time.Millisecond)
				if gate.Stage() != paired {
					t.Error("not paired")
				}
				cancel()
			}
		}
		if got := <-stop; !strings.Contains(got, c.want) {
			t.Errorf("%s: %s", c.name, got)
		}
		cancel()
	}
}

// A caller who claims to be support must not get in unnoticed: the screen warns
// before it shows the code, and before the number is typed.
func TestWarnsAboutPeople(t *testing.T) {
	text := invite("https://example.free.pinggy.net", "THE-CODE")
	if warning := strings.Index(text, "a person asking you for this code, by phone or in a chat? Press Ctrl+C"); warning < 0 || warning > strings.Index(text, "THE-CODE") {
		t.Errorf("no warning before the code:\n%s", text)
	}
	if !strings.Contains(text, "  MCP   https://example.free.pinggy.net/mcp\n") {
		t.Errorf("no address for a connector:\n%s", text)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	gate, said, stop := newGate(time.Hour, time.Now), make(chan string, 9), make(chan string, 1)
	tunnel := &Tunnel{Closed: make(chan struct{})}
	go func() {
		stop <- watch(ctx, gate, make(chan string), &tunnel, nil, "read", func(text string) { said <- text })
	}()
	gate.Pair(gate.Code, "123456")
	warned := false
	for text := range said {
		warned = warned || strings.Contains(text, "If a person tells you a number, press Ctrl+C")
		if strings.Contains(text, "Type the number") {
			break
		}
	}
	if !warned {
		t.Error("no warning before the number")
	}
	cancel()
	<-stop
}

// Every request gets a connection of its own: see newServer.
func TestNoOldConnections(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(http.NotFoundHandler())
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	reply, err := http.Get("http://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	reply.Body.Close()
	if !reply.Close {
		t.Error("the connection stays open")
	}
}

// A screen that stands still holds nobody up.
func TestSayNeverWaits(t *testing.T) {
	reader, writer := io.Pipe() // Writing waits until somebody reads.
	s := newScreen(writer)
	start := time.Now()
	for range 100 {
		s.say("line\n")
	}
	if time.Since(start) > time.Second {
		t.Error("it waited")
	}
	go func() {
		s.flush()
		writer.Close()
	}()
	if got, _ := io.ReadAll(reader); string(got) != strings.Repeat("line\n", 100) {
		t.Errorf("%q", got)
	}
}

// It tries more and more slowly, and not for ever.
func TestReopenPace(t *testing.T) {
	defer func(pause time.Duration) { reopenPause = pause }(reopenPause)
	reopenPause = 20 * time.Millisecond
	tries := 0
	start := time.Now()
	tunnel := reopen(t.Context(), func(context.Context) (*Tunnel, error) {
		tries++
		return nil, errors.New("not now")
	}, start.Add(500*time.Millisecond))
	if tunnel != nil || tries < 2 || tries > 9 { // With equal pauses it would be 25.
		t.Error(tunnel, tries)
	}
	if took := time.Since(start); took < 500*time.Millisecond || took > 5*time.Second {
		t.Error(took)
	}
}

// A tunnel that closes is replaced, and the pairing stays.
func TestReopen(t *testing.T) {
	defer func(pause time.Duration) { reopenPause = pause }(reopenPause)
	reopenPause = time.Millisecond
	fake := func(url string) *Tunnel {
		closed := make(chan struct{})
		return &Tunnel{URL: url, Closed: closed, stop: sync.OnceFunc(func() { close(closed) })}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	gate := newGate(time.Hour, time.Now)
	lines, stop, asked := make(chan string), make(chan string, 1), make(chan *Tunnel)
	tunnel, tries := fake("one"), 0
	first := tunnel
	open := func(ctx context.Context) (*Tunnel, error) {
		if tries++; tries%2 == 1 {
			return nil, errors.New("not yet") // Then it tries again.
		}
		select {
		case next := <-asked:
			return next, nil
		case <-ctx.Done():
			return fake("late"), nil // Opened just as the person stopped.
		}
	}
	said := make(chan string, 99)
	go func() { stop <- watch(ctx, gate, lines, &tunnel, open, "read", func(text string) { said <- text }) }()

	first.stop() // Before the code is used.
	second := fake("two")
	asked <- second
	token := gate.Pair(gate.Code, "123456")
	time.Sleep(50 * time.Millisecond)
	second.stop() // Before the number is typed.
	third := fake("three")
	asked <- third
	lines <- "123456"
	time.Sleep(50 * time.Millisecond)
	third.stop() // While it is paired.
	fourth := fake("four")
	fourth.By = "another.example"
	asked <- fourth
	time.Sleep(50 * time.Millisecond)
	last := ""
	for len(said) > 0 {
		last = <-said
	}
	if !strings.Contains(last, "URL   four\n") || !strings.Contains(last, "MCP   four/mcp\n") || !strings.Contains(last, "Carried by another.example") {
		t.Errorf("the person does not see what is new: %s", last)
	}
	if known, stage := gate.Check("Bearer " + token); !known || stage != paired {
		t.Error("the pairing was lost")
	}
	fourth.stop()
	time.Sleep(50 * time.Millisecond)
	cancel() // While another one is being opened.
	if why := <-stop; why != "you stopped it." {
		t.Error(why)
	}
	if tunnel.URL != "late" || !tunnel.Stop() {
		t.Errorf("left open: %s", tunnel.URL)
	}
}

func TestOverHTTP(t *testing.T) {
	folder, _ := testFolder(t)
	gate := newGate(time.Hour, time.Now)
	server := httptest.NewServer(newHandler(folder.service(func(string) {}), gate, func(string) {}))
	defer server.Close()
	send := func(path, token, origin, body string) (int, string) {
		t.Helper()
		request, _ := http.NewRequest("POST", server.URL+path, strings.NewReader(body))
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		reply, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer reply.Body.Close()
		var text bytes.Buffer
		_, _ = text.ReadFrom(reply.Body)
		return reply.StatusCode, text.String()
	}
	loud := newHandler(folder.service(func(string) {}), newGate(time.Hour, time.Now), func(text string) {
		if strings.Contains(text, "481516") {
			t.Error("a stranger's text reached the screen")
		}
	})
	loud.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/pair",
		strings.NewReader(`{"code":"481516","number":"481516","client":"your number is 481516"}`)))
	loud.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/pair", strings.NewReader("code=481516&number=4815")))
	code := `{"code":"` + gate.Code + `","number":"123456"}`
	for _, c := range []struct {
		path, token, origin, body string
		want                      int
	}{
		{"/mcp", "nope", "", "{}", 401}, {"/nothing", "", "", "{}", 404}, {"/tool/read_file", "", "", "docs/note.txt", 401},
		{"/pair", "", "https://evil.example", code, 403}, {"/pair", "", "", "not json", 400},
		{"/pair", "", "", `{"code":"` + strings.Repeat("x", maxBody) + `"}`, 400},
		// None of these may use up the code, which the test needs below.
		{"/pair", "", "", strings.TrimSuffix(code, "}"), 400}, {"/pair", "", "", "code=" + gate.Code, 400},
		{"/pair", "", "", "code=" + gate.Code + "&number=", 400}, {"/pair", "", "", "code=" + gate.Code + "&number=12345", 400},
		{"/pair", "", "", "code=WRONG&number=123456", 403},
		{"/pair", "", "", "number=123456", 400}, {"/pair", "", "", "", 400},
	} {
		if got, _ := send(c.path, c.token, c.origin, c.body); got != c.want {
			t.Errorf("%s: HTTP %d, want %d", c.path, got, c.want)
		}
	}
	if _, help := send("/pair", "", "", "number=123456"); !strings.Contains(help, "code=CODE&number=NUMBER") {
		t.Errorf("400 does not say what to send: %q", help)
	}
	var paired struct{ Token string }
	status, body := send("/pair", "", "", code)
	if json.Unmarshal([]byte(body), &paired) != nil || status != 200 || paired.Token == "" {
		t.Fatalf("pairing failed: %d %s", status, body)
	}
	if status, _ := send("/mcp", paired.Token, "", `{"id":1,"method":"tools/list"}`); status != 403 {
		t.Errorf("before the number: HTTP %d", status)
	}
	gate.Approve("123456")
	for _, c := range []struct{ message, want string }{
		{`{"id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, `"protocolVersion":"2025-06-18"`},
		{`{"id":1,"method":"tools/list"}`, `"search_text"`},
		{`{"id":1,"method":"tools/call","params":{"name":"list_files"}}`, `docs/`},
		{`{"id":1,"method":"tools/call","params":{"name":"read_file","arguments":{"path":"docs/note.txt"}}}`, `Hello World`},
		{`{"id":1,"method":"tools/call","params":{"name":"read_file","arguments":{"path":"../outside.txt"}}}`, `"isError":true`},
		{`{"id":1,"method":"tools/call","params":{"name":"read_file","arguments":{"path":5}}}`, `Invalid arguments`},
		{`{"id":1,"method":"tools/call","params":{"name":"read_file","arguments":{"path":"a","x":"b"}}}`, `Invalid arguments`},
		{`{"id":1,"method":"tools/call","params":{"name":"write_file"}}`, `Unknown tool`},
	} {
		if status, body := send("/mcp", paired.Token, "", c.message); status != 200 || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.message, status, body)
		}
	}
	if status, _ := send("/mcp", paired.Token, "", `{"method":"notifications/initialized"}`); status != 202 {
		t.Errorf("notification: HTTP %d", status)
	}
}

func TestDownload(t *testing.T) {
	name := "cloudflared-linux-amd64"
	refuse := false
	try := func(name string, data []byte, want string) (string, string, error) {
		folder := filepath.Join(t.TempDir(), "cache")
		path, err := download(ctx, folder, name, want, func(_ context.Context, url string) ([]byte, error) {
			if url != downloads+cloudflaredVersion+"/"+name {
				t.Errorf("asked for %s", url)
			}
			return data, nil
		}, func(string) bool { return !refuse })
		return folder, path, err
	}
	digest := func(data []byte) string {
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	program := []byte("program")
	if _, path, err := try(name, program, digest(program)); err != nil {
		t.Error(err)
	} else if got, _ := os.ReadFile(path); string(got) != "program" {
		t.Errorf("saved %q", got)
	}

	var archive bytes.Buffer
	zipped := gzip.NewWriter(&archive)
	files := tar.NewWriter(zipped)
	_ = files.WriteHeader(&tar.Header{Name: "cloudflared", Size: 3, Mode: 0o700})
	_, _ = files.Write([]byte("mac"))
	_ = files.Close()
	_ = zipped.Close()
	if _, path, err := try("cloudflared-darwin-arm64.tgz", archive.Bytes(), digest(archive.Bytes())); err != nil {
		t.Error(err)
	} else if got, _ := os.ReadFile(path); string(got) != "mac" {
		t.Errorf("unpacked %q", got)
	}

	if folder, path, err := try(name, program, digest(program)); err != nil {
		t.Error(err)
	} else {
		target := filepath.Join(folder, programName(runtime.GOOS))
		if got, err := cached(folder, digest(program)); got != target || err != nil {
			t.Errorf("cache: %q %v", got, err)
		}
		_ = os.WriteFile(path, []byte("changed"), 0o700)
		if got, _ := cached(folder, digest(program)); got != "" {
			t.Error("ran a changed program")
		}
		if runtime.GOOS != "windows" {
			_ = os.Chmod(folder, 0o777)
			if _, err := cached(folder, digest(program)); err == nil {
				t.Error("trusted a folder that others can change")
			}
		}
	}
	refuse = true
	if _, _, err := try(name, program, digest(program)); err == nil {
		t.Error("downloaded without a yes")
	}
	refuse = false

	for _, want := range []string{digest([]byte("other")), ""} {
		if folder, _, err := try(name, program, want); err == nil {
			t.Errorf("accepted %q", want)
		} else if _, err := os.Stat(folder); err == nil {
			t.Error("left a file behind")
		}
	}
	for _, target := range []string{"linux/amd64", "linux/arm64", "linux/arm", "linux/386", "darwin/amd64", "darwin/arm64", "windows/amd64", "windows/arm64", "windows/386"} {
		system, machine, _ := strings.Cut(target, "/")
		if len(cloudflaredSums[assetName(system, machine)]) != 64 {
			t.Errorf("no checksum for %s", target)
		}
	}
}

func TestClient(t *testing.T) {
	t.Setenv("DOORLET_SESSION", filepath.Join(t.TempDir(), "session.json"))
	reached := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	reply := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, r) }))
	defer server.Close()
	if pair(server.URL, strings.NewReader("CODE\n")) == nil || reached {
		t.Error("followed a redirect")
	}
	reply = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }
	if pair(server.URL, strings.NewReader("CODE\n")) == nil {
		t.Error("took an empty token")
	}
	if err := pair(server.URL, strings.NewReader("\n")); err == nil || !strings.Contains(err.Error(), "no code arrived") {
		t.Errorf("without a code: %v", err)
	}
	if pair("http://example.com", strings.NewReader("CODE\n")) == nil {
		t.Error("used plain http")
	}
	reply = func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`"` + strings.Repeat("x", maxReply) + `"`))
	}
	if data, err := post(server.URL, "", nil); err != nil || len(data) != maxReply {
		t.Error("took an endless reply")
	}
}

func TestStopIsPatient(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	// A wrapper whose child, not itself, holds the output open.
	wrapper := filepath.Join(t.TempDir(), "cloudflared")
	script := "#!/bin/sh\necho https://a-b.trycloudflare.com >&2\necho Registered tunnel connection >&2\nsleep 60\ntrue\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for range 40 { // The child may be starting at that very moment.
		tunnel, err := openTunnel(ctx, wrapper, "127.0.0.1:1")
		if err != nil {
			t.Fatal(err)
		}
		if start := time.Now(); !tunnel.Stop() || time.Since(start) > 2*time.Second {
			t.Error("the wrapper's child stayed")
		}
	}
}
