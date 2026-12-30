package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// fakeService is an SSH server that behaves like a tunnel service. It prints
// the given lines, one for each string received.
type fakeService struct {
	key    string
	server string
	print  chan string
	hangUp chan struct{}
	seen   chan string // User and kind of login.
}

func newFakeService(t *testing.T, refuse bool) *fakeService {
	t.Helper()
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(private)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	f := &fakeService{
		key: ssh.FingerprintSHA256(signer.PublicKey()), server: listener.Addr().String(),
		print: make(chan string, 9), hangUp: make(chan struct{}), seen: make(chan string, 9),
	}
	config := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		f.seen <- c.User() + " " + key.Type()
		return nil, nil
	}}
	config.AddHostKey(signer)
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				_, channels, requests, err := ssh.NewServerConn(connection, config)
				if err != nil {
					return
				}
				go func() {
					for request := range requests {
						_ = request.Reply(request.Type == "tcpip-forward" && !refuse, nil)
					}
				}()
				go func() {
					for channel := range channels {
						session, asked, err := channel.Accept()
						if err != nil {
							return
						}
						go func() {
							for request := range asked {
								_ = request.Reply(true, nil)
							}
						}()
						go func() {
							for line := range f.print {
								_, _ = io.WriteString(session.Stderr(), line)
							}
						}()
					}
				}()
				<-f.hangUp
			}()
		}
	}()
	return f
}

func (f *fakeService) service() *sshService {
	return &sshService{name: "fake", by: "fake.example", server: f.server, user: "somebody", key: f.key, port: 80,
		url: regexp.MustCompile(`https://[a-z]+\.fake\.example`)}
}

func TestSSHService(t *testing.T) {
	closes := func(tunnel *Tunnel) bool {
		select {
		case <-tunnel.Closed:
			return true
		case <-time.After(3 * time.Second):
			return false
		}
	}
	t.Run("opens and ends", func(t *testing.T) {
		f := newFakeService(t, false)
		f.print <- "Welcome\r\n\x1b[1mhttps://one.fake.example\x1b[0m is yours\r\n"
		tunnel, err := f.service().open(t.Context(), "127.0.0.1:1")
		if err != nil {
			t.Fatal(err)
		}
		if tunnel.URL != "https://one.fake.example" || tunnel.By != "fake.example" {
			t.Errorf("%+v", tunnel)
		}
		if login := <-f.seen; login != "somebody ssh-ed25519" {
			t.Errorf("logged in as %s", login)
		}
		close(f.hangUp)
		if !closes(tunnel) {
			t.Error("nobody noticed that it ended")
		}
	})
	t.Run("stays when another address is only mentioned", func(t *testing.T) {
		f := newFakeService(t, false)
		f.print <- "https://one.fake.example\n"
		tunnel, err := f.service().open(t.Context(), "127.0.0.1:1")
		if err != nil {
			t.Fatal(err)
		}
		f.print <- "https://two.fake.example\n"
		select {
		case <-tunnel.Closed:
			t.Error("it closed")
		case <-time.After(300 * time.Millisecond):
		}
		if !tunnel.Stop() {
			t.Error("the tunnel stayed")
		}
	})
	t.Run("closes when the address moves", func(t *testing.T) {
		f := newFakeService(t, false)
		service := f.service()
		service.moves = true
		f.print <- "https://one.fake.example\nhttps://one.fake.example\n"
		tunnel, err := service.open(t.Context(), "127.0.0.1:1")
		if err != nil {
			t.Fatal(err)
		}
		f.print <- "https://two.fake.example\n"
		if !closes(tunnel) {
			t.Error("the old address stayed")
		}
	})
	t.Run("wrong key", func(t *testing.T) {
		f := newFakeService(t, false)
		service := f.service()
		service.key = "SHA256:another"
		if _, err := service.open(t.Context(), "127.0.0.1:1"); !errors.Is(err, errStrangeKey) {
			t.Error(err)
		}
		if len(f.seen) > 0 {
			t.Error("it logged in at a strange server")
		}
	})
	t.Run("refused", func(t *testing.T) {
		if _, err := newFakeService(t, true).service().open(t.Context(), "127.0.0.1:1"); err == nil || !strings.Contains(err.Error(), "refused") {
			t.Error(err)
		}
	})
	t.Run("stopped while it waits", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		if _, err := newFakeService(t, false).service().open(ctx, "127.0.0.1:1"); !errors.Is(err, context.DeadlineExceeded) {
			t.Error(err)
		}
	})
}

// quick makes the pauses short, for one test.
func quick(t *testing.T) {
	look, wait, name := lookPause, patience, namePause
	t.Cleanup(func() { lookPause, patience, namePause = look, wait, name })
	lookPause, namePause = time.Millisecond, time.Millisecond
}

// fakeWay opens tunnels that lead to a web server, or fails.
func fakeWay(by string, opens *[]string, address func() string) way {
	return way{by, func(context.Context) (*Tunnel, error) {
		*opens = append(*opens, by)
		url := address()
		if url == "" {
			return nil, errors.New(by + " is down")
		}
		closed := make(chan struct{})
		return &Tunnel{URL: url, By: by, Closed: closed, stop: func() { close(closed) }}, nil
	}}
}

func TestRoute(t *testing.T) {
	quick(t)
	door := newDoorway()
	ours := httptest.NewServer(door)
	defer ours.Close()
	strange := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "Tunnel not found") }))
	defer strange.Close()
	down, good := func() string { return "" }, func() string { return ours.URL }
	var opens []string
	var said strings.Builder
	route := func(ways ...way) *route {
		opens = nil
		said.Reset()
		return &route{ways: ways, id: door.id, say: func(text string) { said.WriteString(text) }}
	}

	r := route(fakeWay("a", &opens, down), fakeWay("b", &opens, func() string { return strange.URL }), fakeWay("c", &opens, good), fakeWay("d", &opens, good))
	tunnel, err := r.first(t.Context())
	if err != nil || tunnel.By != "c" || tunnel.Unseen || strings.Join(opens, "") != "abc" {
		t.Fatal(tunnel, err, opens)
	}
	for _, want := range []string{"through a ...", "did not work here (a is down)", "through b ...", "does not lead to this computer", "through c ..."} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("the person does not see %q:\n%s", want, &said)
		}
	}

	// A network that blocks the address does not prove that it is wrong.
	r = route(fakeWay("a", &opens, func() string { return "http://127.0.0.1:1" }), fakeWay("b", &opens, good))
	if tunnel, err := r.first(t.Context()); err != nil || tunnel.By != "a" || !tunnel.Unseen || !strings.Contains(tunnel.carrier(), "could not check the address") {
		t.Error(tunnel, err)
	}

	// Nothing works, or the person stops.
	if _, err := route(fakeWay("a", &opens, down), fakeWay("b", &opens, down)).first(t.Context()); err == nil || strings.Join(opens, "") != "ab" {
		t.Error(err, opens)
	}
	stopped, stop := context.WithCancel(t.Context())
	r = route(fakeWay("a", &opens, func() string { stop(); return "" }), fakeWay("b", &opens, good))
	if _, err := r.first(stopped); err == nil || strings.Join(opens, "") != "a" {
		t.Error("it went on after Ctrl+C:", err, opens)
	}

	// After a tunnel closed: the same service first, another one only later.
	working := true
	r = route(fakeWay("a", &opens, func() string {
		if working {
			return ours.URL
		}
		return ""
	}), fakeWay("b", &opens, good))
	if _, err := r.first(t.Context()); err != nil {
		t.Fatal(err)
	}
	if tunnel, err := r.again(t.Context()); err != nil || tunnel.By != "a" {
		t.Error(tunnel, err)
	}
	working, patience = false, time.Hour
	if _, err := r.again(t.Context()); err == nil {
		t.Error("it changed the service at once")
	}
	patience = 0
	if tunnel, err := r.again(t.Context()); err != nil || tunnel.By != "b" {
		t.Error(tunnel, err)
	}
	opens, patience = nil, time.Hour
	if tunnel, err := r.again(t.Context()); err != nil || tunnel.By != "b" || strings.Join(opens, "") != "b" {
		t.Error("it does not stay with the new service:", tunnel, err, opens)
	}
}

// Before there is a code, a stranger can only read the public guide.
func TestDoorway(t *testing.T) {
	door := newDoorway()
	server := httptest.NewServer(door)
	defer server.Close()
	get := func(path string) (int, string) {
		reply, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer reply.Body.Close()
		body, _ := io.ReadAll(reply.Body)
		return reply.StatusCode, string(body)
	}
	if status, body := get("/"); status != 200 || !strings.HasPrefix(body, guideStart) {
		t.Error(status, body)
	}
	for _, path := range []string{"/pair", "/tools", "/mcp"} {
		if status, body := get(path); status != 503 || body != "" {
			t.Error(path, status, body)
		}
	}
	door.open(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "inside") }))
	if _, body := get("/tools"); body != "inside" {
		t.Error(body)
	}
}

func TestWaitForName(t *testing.T) {
	quick(t)
	defer func(server string) { nameServer = server }(nameServer)
	const none, unsure, there = `{"Status":3}`, `{"Status":2}`, `{"Status":0,"Answer":[{"data":"192.0.2.1"}]}`
	for _, c := range []struct {
		name    string
		answers []string // The last one repeats. An empty one is a broken reply.
		ended   bool
		want    string
	}{
		{"there", []string{there}, false, ""},
		{"later", []string{none, unsure, none, there}, false, ""},
		{"never", []string{none}, false, errNoName.Error()},
		{"unsure at the end", []string{none, unsure}, false, "deadline"},
		{"blocked", []string{""}, false, ""},
		{"cloudflared ended", []string{none}, true, "ended by itself"},
	} {
		asked := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, c.answers[min(asked, len(c.answers)-1)])
			asked++
		}))
		nameServer = server.URL
		tunnel := &Tunnel{URL: "https://a-b.trycloudflare.com", Closed: make(chan struct{})}
		if c.ended {
			close(tunnel.Closed)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		if err := waitForName(ctx, tunnel); c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v", c.name, err)
		}
		cancel()
		server.Close()
	}
}

// One service cuts what is not answered in 5 seconds. A command that takes
// longer must go on, and its output must not get lost.
func TestQuickAnswers(t *testing.T) {
	s, _ := testCommands(t)
	gate := newGate(time.Hour, time.Now)
	server := httptest.NewServer(newHandler(s.service(), gate, func(string) {}))
	defer server.Close()
	token := gate.Pair(gate.Code, "123456")
	gate.Approve("123456")
	ask := func(tool, body string) (string, time.Duration) {
		request, _ := http.NewRequest("POST", server.URL+"/tool/"+tool, strings.NewReader(body))
		request.Host = "0123456789abcdef-192-0-2-1.serveousercontent.com"
		request.Header.Set("Authorization", "Bearer "+token)
		start := time.Now()
		reply, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer reply.Body.Close()
		text, _ := io.ReadAll(reply.Body)
		return string(text), time.Since(start)
	}
	text, took := ask("run_command", "echo first; sleep 5; echo second")
	if !strings.Contains(text, "first") || !strings.Contains(text, "still running") || took > 4500*time.Millisecond {
		t.Errorf("after %s: %s", took, text)
	}
	if text, took = ask("command_output", "1"); !strings.Contains(text, "second") || !strings.Contains(text, "exit code 0") || took > 4500*time.Millisecond {
		t.Errorf("after %s: %s", took, text)
	}
}

// Every service gets its own header, and the file for curl has them all.
func TestWarningPages(t *testing.T) {
	examples := map[string]string{
		"pinggy": "https://abcde-192-0-2-1.free.pinggy.net", "tunnl": "https://red-fox-a1b2c3d4.tunnl.gg", "localhost.run": "https://0123456789abcd.app.lhr.life",
		"serveo": "https://0123456789abcdef-192-0-2-1.serveousercontent.com", "srv.us": "https://abcdefghijklmnopqrstuvwxyz.srv.us",
	}
	for _, service := range sshServices {
		url := examples[service.name]
		if service.url.FindString("  "+url+"/ and more") != url {
			t.Errorf("%s: the address is not recognised", service.name)
		}
		if got := skipWarning(url); got != service.header {
			t.Errorf("%s: %q", service.name, got)
		}
		text, page := invite(url, "THE-CODE"), guide(strings.TrimPrefix(url, "https://"))
		if service.header != "" && (!strings.Contains(text, service.header) || !strings.Contains(page, "-H '"+service.header+"' -o doorlet.auth") || !strings.Contains(skipWarnings(), service.header+"\n")) {
			t.Errorf("%s: the AI does not learn its header", service.name)
		}
		if service.header == "" && (strings.Contains(text, "warning page") || !strings.Contains(page, "-H 'Accept: text/plain' -o doorlet.auth")) {
			t.Errorf("%s: a header too many", service.name)
		}
		if service.source == "" && !service.extra {
			t.Errorf("%s: only a service that publishes its key may be used unasked", service.name)
		}
	}
	for _, other := range []string{"https://console.serveo.net/settings", "https://tunnl.gg/pricing", "https://admin.localhost.run/"} {
		for _, service := range sshServices {
			if service.url.MatchString(other) {
				t.Errorf("%s takes %s for the address of a tunnel", service.name, other)
			}
		}
	}
}

// A service that opens every time, but closes again soon, must not be used for
// ever: that would keep the others from their turn.
func TestShakyService(t *testing.T) {
	quick(t)
	patience = 300 * time.Millisecond
	door := newDoorway()
	server := httptest.NewServer(door)
	defer server.Close()
	var opens []string
	good := func() string { return server.URL }
	r := &route{ways: []way{fakeWay("shaky", &opens, good), fakeWay("good", &opens, good)}, id: door.id, say: func(string) {}}
	tunnel, err := r.first(t.Context())
	start := time.Now()
	for ; err == nil && tunnel.By == "shaky" && time.Since(start) < 3*time.Second; tunnel, err = r.again(t.Context()) {
		time.Sleep(20 * time.Millisecond) // So long it lived.
	}
	if err != nil || tunnel.By != "good" {
		t.Fatal("it stays with the shaky service:", tunnel, err)
	}
	if took := time.Since(start); took < patience {
		t.Errorf("it changed already after %s", took)
	}

	// One that lived for long gets its full patience again.
	opens = nil
	time.Sleep(patience + 50*time.Millisecond)
	if tunnel, err := r.again(t.Context()); err != nil || tunnel.By != "good" {
		t.Error("it left a service that had worked for long:", tunnel, err)
	}
}
