//go:build tunnel

package main

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
