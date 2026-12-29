package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	releaseAPI = "https://api.github.com/repos/cloudflare/cloudflared/releases/latest"
	downloads  = "https://github.com/cloudflare/cloudflared/releases/download/"
)

var tunnelURL = regexp.MustCompile(`https://[a-z0-9]+(-[a-z0-9]+)+\.trycloudflare\.com`)

func assetName(system, machine string) string {
	switch system {
	case "windows":
		if machine == "arm64" {
			machine = "amd64" // Windows on ARM runs these through emulation.
		}
		return "cloudflared-windows-" + machine + ".exe"
	case "darwin":
		return "cloudflared-darwin-" + machine + ".tgz"
	}
	return "cloudflared-" + system + "-" + machine
}

func cacheFolder() (string, error) {
	if chosen := os.Getenv("POCKETLINK_CACHE"); chosen != "" {
		return filepath.Abs(chosen)
	}
	base, err := os.UserCacheDir()
	return filepath.Join(base, "pocketlink"), err
}

type getter func(ctx context.Context, url string) ([]byte, error)

func fetch(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	reply, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer reply.Body.Close()
	if reply.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", reply.StatusCode, url)
	}
	return io.ReadAll(io.LimitReader(reply.Body, 200<<20))
}

// download saves the official build in the user's own folder: no
// administrator rights needed, and nothing runs unless its checksum matches.
func download(ctx context.Context, folder, name string, get getter, agree func(string) bool) (string, error) {
	data, err := get(ctx, releaseAPI)
	if err != nil {
		return "", fmt.Errorf("cannot download cloudflared: %w", err)
	}
	var release struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name, Digest string
			URL          string `json:"browser_download_url"`
			Size         int64
		}
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return "", fmt.Errorf("cannot read the cloudflared release: %w", err)
	}
	var url, digest string
	var size int64
	for _, asset := range release.Assets {
		if asset.Name == name {
			url, digest, size = asset.URL, asset.Digest, asset.Size
		}
	}
	want, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || !strings.HasPrefix(url, downloads) {
		return "", fmt.Errorf("no verifiable %s in the official release; install cloudflared yourself", name)
	}
	fmt.Printf("\nThis needs Cloudflare's tunnel program, cloudflared %s (%d MB):\n  from     %s\n  SHA-256  %s\n  into     %s\n  terms    https://www.cloudflare.com/website-terms/\n",
		clean(release.Tag), size>>20, clean(url), clean(want), folder)
	if !agree("Download and use it?") {
		return "", errors.New("cloudflared was not downloaded")
	}
	if data, err = get(ctx, url); err != nil {
		return "", fmt.Errorf("cannot download cloudflared: %w", err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
		return "", errors.New("the cloudflared download does not match its official checksum; nothing was run")
	}
	if strings.HasSuffix(name, ".tgz") {
		if data, err = untar(data); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	if err := checkPrivate(folder); err != nil {
		return "", err
	}
	// Write aside, then rename, so an interrupted download is never run.
	part, err := os.CreateTemp(folder, "part-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(part.Name())
	_, err = part.Write(data)
	if err = errors.Join(err, part.Close()); err != nil {
		return "", err
	}
	if err := os.Chmod(part.Name(), 0o700); err != nil {
		return "", err
	}
	target := filepath.Join(folder, programName(runtime.GOOS))
	if err := os.Rename(part.Name(), target); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return target, os.WriteFile(target+".sha256", []byte(hex.EncodeToString(sum[:])), 0o600)
}

// cached returns the saved program if it is recent and unchanged, or "".
func cached(folder string) (string, error) {
	target := filepath.Join(folder, programName(runtime.GOOS))
	info, err := os.Lstat(target)
	if err != nil {
		return "", nil
	}
	if err := checkPrivate(folder); err != nil {
		return "", err
	}
	data, err := os.ReadFile(target)
	want, err2 := os.ReadFile(target + ".sha256")
	sum := sha256.Sum256(data)
	if err != nil || err2 != nil || hex.EncodeToString(sum[:]) != string(want) || time.Since(info.ModTime()) > 30*24*time.Hour {
		return "", nil // Changed, incomplete or old: fetch it again.
	}
	return target, nil
}

func programName(system string) string {
	if system == "windows" {
		return "cloudflared.exe"
	}
	return "cloudflared"
}

func untar(data []byte) ([]byte, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	archive := tar.NewReader(unzipped)
	for {
		header, err := archive.Next()
		if err != nil {
			return nil, fmt.Errorf("no cloudflared in the archive: %w", err)
		}
		if header.Name == "cloudflared" {
			return io.ReadAll(io.LimitReader(archive, 200<<20))
		}
	}
}

func findCloudflared(ctx context.Context, agree func(string) bool) (string, error) {
	if installed, err := exec.LookPath("cloudflared"); err == nil {
		fmt.Println("Using the cloudflared installed on this computer:", installed)
		return installed, nil
	}
	folder, err := cacheFolder()
	if err != nil {
		return "", err
	}
	if program, err := cached(folder); err != nil || program != "" {
		return program, err
	}
	return download(ctx, folder, assetName(runtime.GOOS, runtime.GOARCH), fetch, agree)
}

// Tunnel is a running cloudflared.
type Tunnel struct {
	URL    string
	Closed chan struct{} // Closes when cloudflared ends.
	stop   func()
}

// Stop ends the tunnel and reports whether it is gone.
func (t *Tunnel) Stop() bool {
	t.stop()
	select {
	case <-t.Closed:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

// openTunnel starts an anonymous tunnel to this address.
func openTunnel(ctx context.Context, program, address string) (*Tunnel, error) {
	// An empty settings file, so the tunnel ignores any other Cloudflare setup here.
	empty, err := os.CreateTemp("", "pocketlink-*.yml")
	if err != nil {
		return nil, err
	}
	_ = empty.Close()
	running, stop := context.WithCancel(context.Background())
	command := exec.CommandContext(running, program, "tunnel", "--config", empty.Name(), "--no-autoupdate", "--url", "http://"+address)
	for _, setting := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(setting), "TUNNEL_") {
			command.Env = append(command.Env, setting)
		}
	}
	output, err := command.StderrPipe()
	if err != nil {
		stop()
		return nil, err
	}
	tunnel := &Tunnel{Closed: make(chan struct{}), stop: stop}
	found, started := make(chan string, 1), make(chan error, 1)
	go func() {
		defer close(tunnel.Closed)
		defer os.Remove(empty.Name())
		// Linux ends the child with the thread that started it, so keep the thread.
		runtime.LockOSThread()
		err := startTied(command)
		started <- err
		if err != nil {
			return
		}
		// Keep reading, or cloudflared blocks on a full pipe.
		url, connected := "", false
		for lines := bufio.NewScanner(output); lines.Scan(); {
			if url == "" {
				url = tunnelURL.FindString(lines.Text())
			}
			// The address is printed before the connection is up, so wait for both.
			connected = connected || strings.Contains(lines.Text(), "Registered tunnel connection")
			if url != "" && connected {
				found <- url
				break
			}
		}
		_, _ = io.Copy(io.Discard, output)
		_ = command.Wait()
	}()
	if err := <-started; err != nil {
		tunnel.Stop()
		return nil, fmt.Errorf("cannot run cloudflared (if that folder forbids programs, set POCKETLINK_CACHE to another one): %w", err)
	}
	select {
	case tunnel.URL = <-found:
		return tunnel, nil
	case <-ctx.Done():
		tunnel.Stop()
		return nil, ctx.Err()
	case <-tunnel.Closed:
	case <-time.After(45 * time.Second):
	}
	tunnel.Stop()
	return nil, errors.New("the tunnel did not start; a firewall that blocks outgoing port 7844 can cause this")
}
