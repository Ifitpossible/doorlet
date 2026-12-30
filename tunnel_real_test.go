//go:build tunnel

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

// The key must be the one that Pinggy publishes, and the one it uses.
func TestPinnedPinggy(t *testing.T) {
	if page, err := fetch(t.Context(), "https://pinggy.io/help/"); err != nil {
		t.Error(err)
	} else if !strings.Contains(string(page), pinggyKey) {
		t.Error("pinggy.io publishes another key")
	}
	client, err := dialPinggy(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
}

// waitForName asks Cloudflare whether a new name exists yet. Asking this
// computer too early would make it remember for minutes that there is none.
// It returns errNoName only if Cloudflare's last answer was that there is no
// such name. After any other answer, or none, the test goes on: it then passes
// only if the address works.
func waitForName(t *testing.T, name string) error {
	const noSuchName = 3
	var last error
	for range 40 {
		last = nil
		request, _ := http.NewRequest("GET", "https://cloudflare-dns.com/dns-query?type=A&name="+name, nil)
		request.Header.Set("Accept", "application/dns-json")
		if reply, err := http.DefaultClient.Do(request); err == nil {
			var found struct {
				Status int
				Answer []any
			}
			err = json.NewDecoder(reply.Body).Decode(&found)
			reply.Body.Close()
			if err == nil && len(found.Answer) > 0 {
				time.Sleep(3 * time.Second)
				return nil
			}
			if err == nil && found.Status == noSuchName {
				last = errNoName
			}
		}
		time.Sleep(3 * time.Second)
	}
	t.Log("the new name did not appear in time")
	return last
}

// Cloudflare sometimes needs many minutes to publish a new name, also without
// doorlet: https://github.com/cloudflare/cloudflared/issues/1835
var errNoName = errors.New("Cloudflare has not published the new name")

// These go through the real network, from here to outside and back. Run them
// by hand or in CI: go test -tags tunnel -run TestRealTunnel -v .
func TestRealTunnel(t *testing.T) {
	t.Setenv("DOORLET_CACHE", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("DOORLET_SESSION", filepath.Join(t.TempDir(), "session.json"))
	for name, open := range map[string]func(context.Context, string) (*Tunnel, error){
		"pinggy": openPinggy,
		"cloudflare": func(ctx context.Context, address string) (*Tunnel, error) {
			program, err := findCloudflared(ctx, func(string) bool { return true })
			if err != nil {
				return nil, err
			}
			tunnel, err := openTunnel(ctx, program, address)
			if err != nil {
				return nil, err
			}
			if err := waitForName(t, strings.TrimPrefix(tunnel.URL, "https://")); err != nil {
				select {
				case <-tunnel.Closed:
					return nil, errors.New("cloudflared ended by itself")
				default:
				}
				if !tunnel.Stop() {
					t.Error("the tunnel stayed")
				}
				return nil, err
			}
			return tunnel, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
			defer cancel()
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			tunnel, err := open(ctx, listener.Addr().String())
			if errors.Is(err, errNoName) {
				listener.Close()
				fmt.Println("\n::warning title=Not tested: " + name + "::" + err.Error())
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer tunnel.Stop()
			// Only a folder with test files: never offer commands to the internet here.
			folder, _ := testFolder(t)
			gate := newGate(time.Hour, time.Now)
			server := newServer(newHandler(folder.service(func(text string) { t.Log(text) }), gate, func(text string) { t.Log(text) }))
			go func() { _ = server.Serve(listener) }()
			defer server.Close()
			for err = pair(tunnel.URL, strings.NewReader(gate.Code)); err != nil && ctx.Err() == nil; err = pair(tunnel.URL, strings.NewReader(gate.Code)) {
				t.Log("not reachable yet:", err)
				time.Sleep(5 * time.Second)
			}
			if err != nil {
				t.Fatal(err)
			}
			if call("list_files", "", nil) == nil {
				t.Error("open before the number was typed")
			}
			if gate.Approve(gate.number) != paired {
				t.Fatal("not paired")
			}
			if err := call("read_file", "docs/note.txt", nil); err != nil {
				t.Error(err)
			}
			if call("read_file", "../outside.txt", nil) == nil {
				t.Error("read outside the folder")
			}
			if !tunnel.Stop() {
				t.Error("the tunnel stayed")
			}
		})
	}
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
		tunnel, err := openPinggy(ctx, listener.Addr().String())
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
	if page := ask(first.URL, "", browser, noWarning); !strings.HasPrefix(page, "doorlet:") {
		t.Errorf("%.80q", page)
	}
	file := ask(first.URL+"/pair", `{"code":"`+gate.Code+`","number":"123456"}`, browser, noWarning, "Accept: text/plain")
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
