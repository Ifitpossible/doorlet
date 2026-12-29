package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	pinggyServer = "free.pinggy.io:443"
	// Published on https://pinggy.io/help/; TestPinnedPinggy compares it.
	pinggyKey     = "SHA256:nFd5rfJMGuZXvfeRzJ/BtT3TfksAxTWMajcrHRcI7AM"
	maxForwarded  = 64
	aliveInterval = 20 * time.Second
	aliveLimit    = time.Minute // A shorter pause of the network does no harm.
)

var pinggyURL = regexp.MustCompile(`https://[a-z0-9-]+(\.[a-z0-9-]+)*\.free\.pinggy\.(net|link|io)`)

// dialPinggy needs no account, no download and no ssh program: SSH is built
// in, and nothing about this computer's keys or user name is sent.
func dialPinggy(ctx context.Context) (*ssh.Client, error) {
	connection, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", pinggyServer)
	if err != nil {
		return nil, err
	}
	defer context.AfterFunc(ctx, func() { connection.Close() })()
	secured, channels, requests, err := ssh.NewClientConn(connection, pinggyServer, &ssh.ClientConfig{
		User:              "guest",
		Auth:              []ssh.AuthMethod{ssh.Password("")},
		HostKeyAlgorithms: []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if ssh.FingerprintSHA256(key) != pinggyKey {
				return errors.New("the tunnel server does not have the known key, so somebody may be in between; nothing was shared")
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

// openPinggy starts an anonymous tunnel to this address.
func openPinggy(ctx context.Context, address string) (*Tunnel, error) {
	// A server that says nothing must not keep us waiting.
	ctx, opened := context.WithTimeout(ctx, 40*time.Second)
	defer opened()
	client, err := dialPinggy(ctx)
	if err != nil {
		return nil, fmt.Errorf("cannot reach the tunnel service pinggy.io: %w", err)
	}
	tunnel := &Tunnel{Closed: make(chan struct{}), stop: func() { client.Close() }}
	defer context.AfterFunc(ctx, func() { client.Close() })()
	go func() {
		_ = client.Wait()
		close(tunnel.Closed)
	}()
	fail := func(err error) (*Tunnel, error) {
		tunnel.Stop()
		return nil, fmt.Errorf("the tunnel service pinggy.io did not open a tunnel: %w", err)
	}

	go forward(client.HandleChannelOpen("forwarded-tcpip"), address)
	wanted := ssh.Marshal(struct {
		Address string
		Port    uint32
	}{"localhost", 0})
	if ok, _, err := client.SendRequest("tcpip-forward", true, wanted); err != nil || !ok {
		return fail(errors.Join(errors.New("forwarding was refused"), err))
	}
	session, err := client.NewSession()
	if err != nil {
		return fail(err)
	}
	output, err := session.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	if err := session.Shell(); err != nil {
		return fail(err)
	}
	found := make(chan string, 1)
	go func() {
		for lines := bufio.NewScanner(output); lines.Scan(); {
			if url := pinggyURL.FindString(lines.Text()); url != "" {
				found <- url
				break
			}
		}
		_, _ = io.Copy(io.Discard, output)
	}()
	select {
	case tunnel.URL = <-found:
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
