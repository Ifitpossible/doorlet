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

// The one cloudflared release that doorlet downloads. To update it, change
// the version, run TestPinnedCloudflared and copy the checksums it prints.
const cloudflaredVersion = "2026.12.2"

const downloads = "https://github.com/cloudflare/cloudflared/releases/download/"

var cloudflaredSums = map[string]string{
	"cloudflared-darwin-amd64.tgz": "f64432dc7b116f78f70853900cc2bb2fd8bc2d9b38acd704b23dcdce2cacfa97",
	"cloudflared-darwin-arm64.tgz": "9a01239dc2fbdb1af4b7ea7230db612069ae2e6a2ca4466ee70e18b04b7156e3",
	"cloudflared-linux-386":        "ebd67ce26bd6853563b4c1d54ab08f9a48dae125a5de07fd3274c9e1dccc85a2",
	"cloudflared-linux-amd64":      "758796d8fdea3c095a6899865e50a7a80b99d12d63a6e0e881ac14dcb1da51c2",
	"cloudflared-linux-arm":        "e175a36a85d351d0eb2078bd1f7b7b1ce65330644ab85ce30849244f4eb60010",
	"cloudflared-linux-arm64":      "4dcab96c353485a9b7f3919c2762f2875560553469460c821a696b6f16e2d947",
	// Not files of the release, but the programs inside the two archives.
	"cloudflared-darwin-amd64": "9baf2bba0c2d8e7cf4e78e7a452cd69a045d4c02d4b46e2267d2bb8e5230bbe7",
	"cloudflared-darwin-arm64": "fc141a98e7ea45a691b9c5b72fde614b1e5f17bf4ae3e499084a8da6d6595082",

	"cloudflared-windows-386.exe":   "017709a6d7e6bebb1e6691a0e856002a78ba1431531a31495ce85a04c69305b1",
	"cloudflared-windows-amd64.exe": "6957105acaf646bd45a85f651057bde93738a7124dc41d6324f8abfe530a7264",
}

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
	if chosen := os.Getenv("DOORLET_CACHE"); chosen != "" {
		return filepath.Abs(chosen)
	}
	base, err := os.UserCacheDir()
	return filepath.Join(base, "doorlet"), err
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
func download(ctx context.Context, folder, name, want string, get getter, agree func(string) bool) (string, error) {
	if want == "" {
		return "", fmt.Errorf("there is no known %s; install cloudflared yourself", name)
	}
	url := downloads + cloudflaredVersion + "/" + name
	fmt.Printf("\nThis needs Cloudflare's tunnel program, cloudflared %s (about 50 MB):\n  from     %s\n  SHA-256  %s\n  into     %s\n  terms    https://www.cloudflare.com/website-terms/\n",
		cloudflaredVersion, url, want, folder)
	if !agree("Download and use it?") {
		return "", errors.New("cloudflared was not downloaded")
	}
	data, err := get(ctx, url)
	if err != nil {
		return "", fmt.Errorf("cannot download cloudflared: %w", err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
		return "", errors.New("the cloudflared download does not match its known checksum; nothing was run")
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
	return target, os.Rename(part.Name(), target)
}

// cached returns the saved program if it has the checksum above, or "".
func cached(folder, want string) (string, error) {
	target := filepath.Join(folder, programName(runtime.GOOS))
	if _, err := os.Lstat(target); err != nil {
		return "", nil
	}
	if err := checkPrivate(folder); err != nil {
		return "", err
	}
	data, err := os.ReadFile(target)
	sum := sha256.Sum256(data)
	if err != nil || hex.EncodeToString(sum[:]) != want {
		return "", nil // Changed or incomplete: fetch it again.
	}
	return target, nil
}

func programName(system string) string {
	if system == "windows" {
		return "cloudflared-" + cloudflaredVersion + ".exe"
	}
	return "cloudflared-" + cloudflaredVersion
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
	name := assetName(runtime.GOOS, runtime.GOARCH)
	if program, err := cached(folder, cloudflaredSums[strings.TrimSuffix(name, ".tgz")]); err != nil || program != "" {
		return program, err
	}
	return download(ctx, folder, name, cloudflaredSums[name], fetch, agree)
}

// Tunnel is an open connection to a service that gives us a public address.
type Tunnel struct {
	URL    string
	By     string        // Who carries the traffic.
	Note   string        // What the person should know about this service.
	Unseen bool          // This network cannot show whether it works.
	Closed chan struct{} // Closes when the tunnel ends.
	stop   func()
}

func (t *Tunnel) ended() bool {
	select {
	case <-t.Closed:
		return true
	default:
		return false
	}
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
	empty, err := os.CreateTemp("", "doorlet-*.yml")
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
	tunnel := &Tunnel{By: "Cloudflare", Closed: make(chan struct{}), stop: stop}
	found, started := make(chan string, 1), make(chan error, 1)
	go func() {
		defer close(tunnel.Closed)
		defer os.Remove(empty.Name())
		// Linux ends the child with the thread that started it, so keep the thread.
		runtime.LockOSThread()
		finish, err := startTied(command)
		started <- err
		if err != nil {
			return
		}
		defer func() { _ = finish() }()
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
		return nil, fmt.Errorf("cannot run cloudflared (if that folder forbids programs, set DOORLET_CACHE to another one): %w", err)
	}
	select {
	case tunnel.URL = <-found:
		return tunnel, nil
	case <-ctx.Done():
		tunnel.Stop()
		return nil, ctx.Err()
	case <-tunnel.Closed:
	case <-time.After(90 * time.Second): // Falling back from QUIC to HTTP/2 takes a while.
	}
	tunnel.Stop()
	return nil, errors.New("the tunnel did not start; a firewall that blocks outgoing port 7844 can cause this")
}

var (
	namePause = 3 * time.Second // A variable for the tests.
	errNoName = errors.New("Cloudflare has not published the new address")
)

// waitForName waits until Cloudflare has published the name of a new tunnel.
// That can take ten minutes: https://github.com/cloudflare/cloudflared/issues/1835
// Asking this computer too early would make it remember that there is none.
// It returns errNoName only if Cloudflare's last answer was exactly that. If a
// network blocks the question, it does not wait.
func waitForName(ctx context.Context, tunnel *Tunnel) error {
	missing := false
	for silent := 0; silent < 5; {
		found, none, err := askForName(ctx, strings.TrimPrefix(tunnel.URL, "https://"))
		if found {
			return nil
		}
		if ctx.Err() == nil { // Else it was only the end of the waiting.
			missing = none
			if silent++; err == nil {
				silent = 0
			}
		}
		select {
		case <-tunnel.Closed:
			return errors.New("cloudflared ended by itself")
		case <-ctx.Done():
			if missing {
				return errNoName
			}
			return ctx.Err()
		case <-time.After(namePause):
		}
	}
	return nil
}

// A variable for the tests.
var nameServer = "https://cloudflare-dns.com/dns-query"

// askForName asks Cloudflare whether it knows an address for this name, or
// whether it says that there is no such name.
func askForName(ctx context.Context, name string) (found, none bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, nameServer+"?type=A&name="+name, nil)
	if err != nil {
		return false, false, err
	}
	request.Header.Set("Accept", "application/dns-json")
	reply, err := http.DefaultClient.Do(request)
	if err != nil {
		return false, false, err
	}
	defer reply.Body.Close()
	var answer struct {
		Status int
		Answer []any
	}
	if err := json.NewDecoder(io.LimitReader(reply.Body, 1<<16)).Decode(&answer); err != nil {
		return false, false, err
	}
	const noSuchName = 3
	return len(answer.Answer) > 0, answer.Status == noSuchName, nil
}
