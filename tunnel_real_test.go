//go:build tunnel

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Compares the checksums in tunnel.go with the ones GitHub publishes.
func TestPinnedCloudflared(t *testing.T) {
	request, _ := http.NewRequest("GET", "https://api.github.com/repos/cloudflare/cloudflared/releases/tags/"+cloudflaredVersion, nil)
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	reply, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer reply.Body.Close()
	var release struct {
		Body   string
		Assets []struct{ Name, Digest string }
	}
	if err := json.NewDecoder(reply.Body).Decode(&release); err != nil || reply.StatusCode != 200 {
		t.Fatal(reply.Status, err)
	}
	wanted := map[string]bool{}
	for _, target := range []string{"linux/amd64", "linux/arm64", "linux/arm", "linux/386", "darwin/amd64", "darwin/arm64", "windows/amd64", "windows/386"} {
		system, machine, _ := strings.Cut(target, "/")
		wanted[assetName(system, machine)] = true
	}
	for _, name := range []string{"cloudflared-darwin-amd64", "cloudflared-darwin-arm64"} {
		data, err := fetch(t.Context(), downloads+cloudflaredVersion+"/"+name+".tgz")
		if err != nil {
			t.Fatal(err)
		}
		if data, err = untar(data); err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != cloudflaredSums[name] {
			t.Errorf("%q: %x", name, sum)
		}
	}
	for _, asset := range release.Assets {
		if wanted[asset.Name] && "sha256:"+cloudflaredSums[asset.Name] != asset.Digest {
			digest := strings.TrimPrefix(asset.Digest, "sha256:")
			t.Errorf("%q: %q, // in release notes: %v", asset.Name, digest, strings.Contains(release.Body, digest))
		}
		delete(wanted, asset.Name)
	}
	if len(wanted) > 0 {
		t.Errorf("not in the release: %v", wanted)
	}
}

// Every service that is used unasked publishes its key. It must be the one in
// services.go, and the one that the service really has.
func checkKey(t *testing.T, service sshService) {
	if service.source != "" {
		if page, err := fetch(t.Context(), service.source); err != nil {
			t.Error(err)
		} else if !strings.Contains(string(page), service.key) {
			t.Errorf("%s publishes another key", service.source)
		}
	}
	client, err := service.dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
}

func TestPinnedKey(t *testing.T) {
	checkKey(t, sshServices[0]) // TestServices looks at the others.
}

// visit goes through the real network as an AI does with curl: from here to
// outside and back. Only a folder with test files is offered to the internet.
func visit(t *testing.T, open func(context.Context, string) (*Tunnel, error), hold time.Duration) {
	ctx, cancel := context.WithTimeout(t.Context(), hold+25*time.Minute)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	door := newDoorway()
	server := newServer(door)
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	start := time.Now()
	tunnel, err := open(ctx, listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Stop()
	t.Logf("open after %.1f s", time.Since(start).Seconds())
	if seen := lookFromOutside(ctx, tunnel.URL, door.id); seen != leadsHere {
		t.Fatalf("what doorlet sees from outside: %d", seen)
	}
	t.Logf("seen from outside after %.1f s", time.Since(start).Seconds())

	folder, _ := testFolder(t)
	service, gate := folder.service(func(string) {}), newGate(time.Hour, time.Now)
	service.tools = append(service.tools, tool{name: "slow", run: func(ctx context.Context, _ string) (string, error) {
		end, _ := ctx.Deadline() // The longest that doorlet lets an AI wait.
		time.Sleep(time.Until(end) - time.Second)
		return "slow but here", nil
	}})
	door.open(newHandler(service, gate, func(string) {}))
	ask := func(path, body string, headers ...string) (int, string) {
		request, _ := http.NewRequestWithContext(ctx, map[bool]string{true: "GET", false: "POST"}[body == ""], tunnel.URL+path, strings.NewReader(body))
		for _, header := range headers {
			if name, value, ok := strings.Cut(header, ": "); ok {
				request.Header.Set(name, value)
			}
		}
		reply, err := http.DefaultClient.Do(request)
		if err != nil {
			return 0, err.Error()
		}
		defer reply.Body.Close()
		data, _ := io.ReadAll(reply.Body)
		return reply.StatusCode, string(data)
	}
	const curl, browser = "User-Agent: curl/8.9.1", "User-Agent: Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/143.0.0.0 Safari/537.36"
	if _, page := ask("/", "", curl); !strings.Contains(page, "curl -sSf "+tunnel.URL+"/pair ") {
		t.Errorf("the guide does not name the public address: %.400q", page)
	}
	if status, page := ask("/", "", browser, skipWarning(tunnel.URL)); !strings.HasPrefix(page, guideStart) {
		t.Errorf("like a browser: %d %.80q", status, page)
	}
	status, file := ask("/pair", `{"code":"`+gate.Code+`","number":"123456"}`, browser, skipWarning(tunnel.URL), "Accept: text/plain")
	if status != 200 {
		t.Fatalf("pairing: %d %.80q", status, file)
	}
	inside := append(strings.Split(strings.TrimSpace(file), "\n"), browser)
	if status, _ := ask("/tools", "", inside...); status != 403 {
		t.Errorf("before the number was typed: %d", status)
	}
	if gate.Approve("123456") != paired {
		t.Fatal("not paired")
	}
	if status, text := ask("/tool/read_file", "docs/note.txt", inside...); status != 200 {
		t.Errorf("reading: %d %.80q", status, text)
	}
	if status, _ := ask("/tool/read_file", "docs/note.txt", browser, skipWarning(tunnel.URL)); status != 401 {
		t.Errorf("without the token: %d", status)
	}
	if status, text := ask("/tool/slow", "x", inside...); status != 200 || !strings.Contains(text, "slow but here") {
		t.Errorf("a slow answer: %d %.80q", status, text)
	}
	if hold > 0 {
		// Longer than keepAlive waits for a server that does not answer it.
		select {
		case <-tunnel.Closed:
			t.Errorf("it closed by itself after %.0f s", time.Since(start).Seconds())
		case <-time.After(hold):
		}
		if status, text := ask("/tool/read_file", "docs/note.txt", inside...); status != 200 {
			t.Errorf("after a pause of %s: %d %.80q", hold, status, text)
		}
	}
	if !tunnel.Stop() {
		t.Error("the tunnel stayed")
	}
	t.Logf("done after %.0f s", time.Since(start).Seconds())
}

// Only the first service must work before a release. A fault of the others,
// which are there in case that one fails, must not hold up everything:
// TestServices looks at them, and a person reads the result.
func TestRealTunnel(t *testing.T) {
	visit(t, sshServices[0].open, 0)
}

// go test -tags tunnel -run TestServices -v . -timeout 30m . (takes three minutes, and
// ten more while Cloudflare is slow to publish new names)
func TestServices(t *testing.T) {
	const hold = 100 * time.Second
	t.Setenv("DOORLET_CACHE", filepath.Join(t.TempDir(), "cache"))
	for _, service := range sshServices {
		t.Run(service.name, func(t *testing.T) {
			t.Parallel()
			checkKey(t, service)
			visit(t, service.open, hold)
		})
	}
	t.Run(viaCloudflare, func(t *testing.T) {
		t.Parallel()
		visit(t, func(ctx context.Context, address string) (*Tunnel, error) {
			agreed := make(chan string, 1)
			agreed <- "y"
			ways, err := options{via: viaCloudflare}.ways(ctx, address, agreed, func(text string) { t.Log(text) })
			if err != nil {
				return nil, err
			}
			return ways[0].open(ctx)
		}, hold)
	})
}

// Cuts a real tunnel after pairing: the token must work at the new address,
// also for an AI whose requests look like a browser's.
func TestRealReopen(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	folder, _ := testFolder(t)
	gate := newGate(time.Hour, time.Now)
	server := newServer(newHandler(folder.service(func(string) {}), gate, func(string) {}))
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	opened := make(chan *Tunnel, 2)
	open := func(ctx context.Context) (*Tunnel, error) {
		tunnel, err := sshServices[0].open(ctx, listener.Addr().String())
		if err == nil {
			opened <- tunnel
		}
		return tunnel, err
	}
	tunnel, err := open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lines, stop := make(chan string), make(chan string, 1)
	watching, stopWatching := context.WithCancel(ctx)
	go func() { stop <- watch(watching, gate, lines, &tunnel, open, "read", func(text string) { t.Log(text) }) }()
	defer func() {
		stopWatching()
		<-stop
		tunnel.Stop()
	}()

	ask := func(url, body string, headers ...string) string {
		for ctx.Err() == nil {
			request, _ := http.NewRequestWithContext(ctx, map[bool]string{true: "GET", false: "POST"}[body == ""], url, strings.NewReader(body))
			for _, header := range headers {
				name, value, _ := strings.Cut(header, ": ")
				request.Header.Set(name, value)
			}
			if reply, err := http.DefaultClient.Do(request); err == nil {
				data, _ := io.ReadAll(reply.Body)
				reply.Body.Close()
				if reply.StatusCode == 200 {
					return string(data)
				}
				t.Log(reply.Status)
			}
			time.Sleep(3 * time.Second)
		}
		return ""
	}
	browser := "User-Agent: Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/143.0.0.0 Safari/537.36"
	first := <-opened
	if page := ask(first.URL, "", browser, skipWarning(first.URL)); !strings.HasPrefix(page, "doorlet:") {
		t.Errorf("%.80q", page)
	}
	file := ask(first.URL+"/pair", `{"code":"`+gate.Code+`","number":"123456"}`, browser, skipWarning(first.URL), "Accept: text/plain")
	lines <- "123456"
	first.Stop()
	second := <-opened
	if second.URL == first.URL {
		t.Log("the same address again")
	}
	headers := append(strings.Split(strings.TrimSpace(file), "\n"), browser)
	if tools := ask(second.URL+"/tools", "", headers...); !strings.Contains(tools, "/tool/read_file") {
		t.Errorf("%.80q", tools)
	}
}
