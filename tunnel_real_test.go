//go:build tunnel

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// Goes through the real Cloudflare network. Run by hand or in CI:
// go test -tags tunnel -run TestRealTunnel -v .
func TestRealTunnel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	t.Setenv("POCKETLINK_CACHE", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("POCKETLINK_SESSION", filepath.Join(t.TempDir(), "session.json"))
	folder, _ := testFolder(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	program, err := findCloudflared(ctx, func(string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	tunnel, err := openTunnel(ctx, program, listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Stop()
	gate := newGate(time.Hour, time.Now)
	server := newServer(newHandler(folder, gate, func(text string) { t.Log(text) }))
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	// The new name takes a moment to appear, and asking too early can cache its absence.
	time.Sleep(15 * time.Second)
	for err = pair(tunnel.URL, strings.NewReader(gate.Code)); err != nil && ctx.Err() == nil; err = pair(tunnel.URL, strings.NewReader(gate.Code)) {
		t.Log("not reachable yet:", err)
		time.Sleep(5 * time.Second)
	}
	if err != nil {
		t.Fatal(err)
	}
	if call("list_files", "{}") == nil {
		t.Error("open before the number was typed")
	}
	if gate.Approve(gate.number) != paired {
		t.Fatal("not paired")
	}
	if err := call("read_file", `{"path":"docs/note.txt"}`); err != nil {
		t.Error(err)
	}
	if call("read_file", `{"path":"../outside.txt"}`) == nil {
		t.Error("read outside the folder")
	}
	tunnel.Stop()
	if entries, _ := os.ReadDir(os.Getenv("POCKETLINK_CACHE")); len(entries) == 0 {
		t.Log("used the installed cloudflared")
	}
}
