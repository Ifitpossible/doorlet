package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	dialLimit    = 10 * time.Second
	openLimit    = 25 * time.Second // A server that says nothing must not keep us waiting.
	maxForwarded = 64
)

// Variables for the tests.
var (
	aliveInterval = 20 * time.Second
	aliveLimit    = time.Minute // A shorter pause of the network does no harm.
)

// sshService gives anonymous tunnels over SSH: no account, no download and no
// ssh program, because SSH is built in.
type sshService struct {
	name   string // For --via.
	by     string // Who carries the traffic, as people know it.
	server string
	user   string
	key    string // Without this host key there is no connection.
	source string // Where the service itself publishes the key; empty if it does not.
	port   uint32 // What to ask for; it means something else at each service.
	url    *regexp.Regexp
	header string         // Without it, whatever looks like a browser gets a warning page.
	moves  bool           // It may announce a new address while the tunnel is open.
	ends   *regexp.Regexp // It says this at its time limit, but stays connected.
	note   string         // What the person should know.
	extra  bool           // Only used when asked for by name.
	quick  bool           // It gives up when there is no answer after 5 seconds.
}

// In the order in which they are tried. The first and the last use port 443,
// which is open in more networks than 22, the port of SSH.
var sshServices = []sshService{
	{
		name: "pinggy", by: "pinggy.io", server: "free.pinggy.io:443", user: "guest",
		key: "SHA256:nFd5rfJMGuZXvfeRzJ/BtT3TfksAxTWMajcrHRcI7AM", source: "https://pinggy.io/help/",
		url:    regexp.MustCompile(`https://[a-z0-9-]+(\.[a-z0-9-]+)*\.free\.pinggy\.(net|link|io)`),
		header: "X-Pinggy-No-Screen: true",
	},
	{
		name: "tunnl", by: "tunnl.gg", server: "proxy.tunnl.gg:22", user: "doorlet", port: 80,
		key: "SHA256:5uQ6VobmUpY4wyMmm5jnAwFtt3aX06WYDDM4ER+2WUw", source: "https://tunnl.gg/docs",
		url:    regexp.MustCompile(`https://[a-z0-9-]+\.tunnl\.gg`),
		header: "tunnl-skip-browser-warning: 1",
	},
	{
		name: "localhost.run", by: "localhost.run", server: "localhost.run:22", user: "nokey", port: 80,
		key: "SHA256:pG6qrBxubYfWa1Zadu/V0NUgjEDiBds/7e2xzte/QNM", source: "https://localhost.run/docs/security",
		url:   regexp.MustCompile(`https://[a-z0-9-]+(\.[a-z0-9-]+)*\.lhr\.life`),
		moves: true, note: "It may change the address during the session.",
	},
	{
		name: "serveo", by: "serveo.net", server: "serveo.net:443", user: "doorlet", port: 80,
		key: "SHA256:GnmVK+70U6GqbupoV+gg7LnHHUsW1IjrK0cLqvDJxIk", source: "https://serveo.net/docs",
		url:    regexp.MustCompile(`https://[a-z0-9-]+\.serveousercontent\.com`),
		header: "serveo-skip-browser-warning: true",
		note:   "It ends every 10 minutes, and then the address changes.",
		quick:  true,
		ends:   regexp.MustCompile(`forwarding for \S+ expired`),
	},
	{
		name: "srv.us", by: "srv.us", server: "srv.us:22", user: "doorlet", port: 1,
		// It publishes no key. This one was the same from two networks on 2026-12-30.
		key:   "SHA256:oG4TmU4TFvLkEOWN80+x+ITOMfFRyusJ1IC7ZBYAKTM",
		url:   regexp.MustCompile(`https://[a-z0-9]+\.srv\.us`),
		extra: true,
	},
}

// skipWarning is the header for the service at this address, if it needs one.
func skipWarning(url string) string {
	for _, service := range sshServices {
		if service.header != "" && service.url.MatchString(url) {
			return service.header
		}
	}
	return ""
}

// skipWarnings has the headers of all services, one in each line, because a
// tunnel may move to another service. A service ignores those of the others.
func skipWarnings() string {
	var all strings.Builder
	for _, service := range sshServices {
		if service.header != "" {
			all.WriteString(service.header + "\n")
		}
	}
	return all.String()
}

// answerWithin is how long an AI at this address may wait for an answer. A
// command that needs longer goes on, and the AI asks again.
func answerWithin(url string) time.Duration {
	for _, service := range sshServices {
		if service.quick && service.url.MatchString(url) {
			return 4 * time.Second
		}
	}
	return callLasts
}

// Some services want a key. This one lives only as long as the program: the
// keys and the user name of this computer are never sent.
var passingKey = sync.OnceValues(func() (ssh.Signer, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(private)
})

var errStrangeKey = errors.New("the tunnel server does not have the known key, so somebody may be in between; doorlet does not use it")

var errSilent = fmt.Errorf("no answer in %d seconds", int(openLimit.Seconds()))

// short keeps a server from filling the screen with its words.
func short(err error) error {
	if text := []rune(err.Error()); len(text) > 200 {
		return errors.New(string(text[:200]) + " ...")
	}
	return err
}

func (s *sshService) dial(ctx context.Context) (*ssh.Client, error) {
	signer, err := passingKey()
	if err != nil {
		return nil, err
	}
	connection, err := (&net.Dialer{Timeout: dialLimit}).DialContext(ctx, "tcp", s.server)
	if err != nil {
		return nil, err
	}
	defer context.AfterFunc(ctx, func() { connection.Close() })()
	algorithms := []string{ssh.KeyAlgoED25519}
	if s.name == "pinggy" { // It has only this older kind.
		algorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	nothing := func(_, _ string, questions []string, _ []bool) ([]string, error) {
		return make([]string, len(questions)), nil
	}
	secured, channels, requests, err := ssh.NewClientConn(connection, s.server, &ssh.ClientConfig{
		User:              s.user,
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer), ssh.KeyboardInteractive(nothing), ssh.Password("")},
		HostKeyAlgorithms: algorithms,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != s.key {
				return errStrangeKey
			}
			return nil
		},
	})
	if err != nil {
		connection.Close()
		return nil, err
	}
	return ssh.NewClient(secured, channels, requests), nil
}

// open starts an anonymous tunnel to this address.
func (s *sshService) open(ctx context.Context, address string) (*Tunnel, error) {
	ctx, opened := context.WithTimeoutCause(ctx, openLimit, errSilent)
	defer opened()
	reason := func(err error) error {
		if ctx.Err() != nil { // Then the error only says that we closed it.
			return context.Cause(ctx)
		}
		return short(err)
	}
	client, err := s.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("cannot reach %s: %w", s.by, reason(err))
	}
	tunnel := &Tunnel{By: s.by, Note: s.note, Closed: make(chan struct{}), stop: func() { client.Close() }}
	defer context.AfterFunc(ctx, func() { client.Close() })()
	texts, output := io.Pipe()
	go func() {
		_ = client.Wait()
		output.Close()
		close(tunnel.Closed)
	}()
	fail := func(err error) (*Tunnel, error) {
		err = reason(err)
		tunnel.Stop()
		return nil, fmt.Errorf("%s did not open a tunnel: %w", s.by, err)
	}

	go forward(client.HandleChannelOpen("forwarded-tcpip"), address)
	found := make(chan string, 1)
	go func() {
		first := ""
		for lines := bufio.NewScanner(texts); lines.Scan(); {
			url := s.url.FindString(lines.Text())
			switch {
			case first == "":
				if url != "" {
					first = url
					found <- url
				}
			case s.moves && url != "" && url != first, s.ends != nil && s.ends.MatchString(lines.Text()):
				client.Close() // Open again: then the person hears of the new address.
			}
		}
		_, _ = io.Copy(io.Discard, texts)
	}()
	// Like the usual ssh program: ask for the tunnel, then for a shell, whose
	// text has the address. Some answer the first only after the second, and
	// some never answer the second.
	refused := make(chan error, 1)
	go func() {
		wanted := ssh.Marshal(struct {
			Address string
			Port    uint32
		}{"localhost", s.port})
		if ok, _, err := client.SendRequest("tcpip-forward", true, wanted); err != nil || !ok {
			refused <- errors.Join(errors.New("forwarding was refused"), err)
		}
	}()
	select {
	case err := <-refused:
		return fail(err)
	case <-time.After(200 * time.Millisecond): // So that it is asked first.
	}
	shell, requests, err := client.OpenChannel("session", nil)
	if err != nil {
		return fail(err)
	}
	go ssh.DiscardRequests(requests)
	go func() { _, _ = io.Copy(output, shell) }()
	go func() { _, _ = io.Copy(output, shell.Stderr()) }()
	go func() { _, _ = shell.SendRequest("shell", true, nil) }()
	select {
	case tunnel.URL = <-found:
	case err := <-refused:
		return fail(err)
	case <-ctx.Done():
		return fail(ctx.Err())
	case <-tunnel.Closed:
		return fail(errors.New("it closed the connection"))
	}
	go keepAlive(client, tunnel.Closed)
	return tunnel, nil
}

// keepAlive notices a dead connection, for example after a change of network.
func keepAlive(client *ssh.Client, closed <-chan struct{}) {
	for {
		select {
		case <-closed:
			return
		case <-time.After(aliveInterval):
		}
		answered := make(chan error, 1)
		go func() {
			_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
			answered <- err
		}()
		select {
		case err := <-answered:
			if err == nil {
				continue
			}
		case <-time.After(aliveLimit):
		}
		client.Close()
		return
	}
}

// forward connects each visitor of the tunnel to our own server.
func forward(visitors <-chan ssh.NewChannel, address string) {
	places := make(chan struct{}, maxForwarded)
	for visitor := range visitors {
		select {
		case places <- struct{}{}:
		default:
			_ = visitor.Reject(ssh.ResourceShortage, "busy")
			continue
		}
		go func() {
			defer func() { <-places }()
			local, err := net.Dial("tcp", address)
			if err != nil {
				_ = visitor.Reject(ssh.ConnectionFailed, "ended")
				return
			}
			defer local.Close()
			remote, requests, err := visitor.Accept()
			if err != nil {
				return
			}
			defer remote.Close()
			go ssh.DiscardRequests(requests)
			var both sync.WaitGroup
			both.Go(func() {
				_, _ = io.Copy(local, remote)
				_ = local.(*net.TCPConn).CloseWrite()
			})
			both.Go(func() {
				_, _ = io.Copy(remote, local)
				_ = remote.CloseWrite()
				_ = local.Close() // Our server is done, so nothing more can be asked.
				_ = remote.Close()
			})
			both.Wait()
		}()
	}
}
