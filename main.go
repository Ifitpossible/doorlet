// Pocketlink shares one folder, read-only, with a paired AI over MCP.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

var appVersion = "dev" // build.sh sets this.

func readLines(input io.Reader) <-chan string {
	lines := make(chan string)
	go func() {
		for scanner := bufio.NewScanner(input); scanner.Scan(); {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	return lines
}

func agree(ctx context.Context, lines <-chan string, question string) bool {
	fmt.Print(question + " [y/N] ")
	select {
	case line := <-lines: // Empty, so no, when the input has ended.
		return strings.EqualFold(strings.TrimSpace(line), "y")
	case <-ctx.Done():
		return false
	}
}

func share(name string, minutes int, local bool) error {
	folder, err := openFolder(name)
	if err != nil {
		return err
	}
	// Without this, a closed output would end the program before it cleans up.
	signal.Ignore(syscall.SIGPIPE)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	lines := readLines(os.Stdin)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	url, tunnel := "http://"+listener.Addr().String(), &Tunnel{Closed: make(chan struct{})}
	if !local {
		program, err := findCloudflared(ctx, func(question string) bool { return agree(ctx, lines, question) })
		if err == nil {
			fmt.Println("Opening the tunnel ...")
			tunnel, err = openTunnel(ctx, program, listener.Addr().String())
		}
		if ctx.Err() != nil {
			return errors.New("stopped; nothing was shared")
		}
		if err != nil {
			return err
		}
		url = tunnel.URL
	}

	// The code's five minutes start only now that the tunnel is up.
	gate := newGate(time.Duration(minutes)*time.Minute, time.Now)
	server := newServer(newHandler(folder, gate, func(text string) {
		fmt.Println(time.Now().Format("15:04:05"), text)
	}))
	go func() { _ = server.Serve(listener) }()

	fmt.Printf("\nSharing (read-only): %s\n\n  URL   %s\n  CODE  %s\n\n", clean(folder.Path), url, gate.Code)
	fmt.Println("Give both to your AI, and to nobody else: a photo of the code is as good as the code.")
	fmt.Println("The code works once, for 5 minutes. Press Ctrl+C to disconnect.")
	why := watch(ctx, gate, lines, tunnel.Closed)

	// Disconnect first, talk later.
	_ = server.Close()
	stopped := local || tunnel.Stop()
	fmt.Println("\nDisconnected: " + why)
	if !stopped {
		return errors.New("cloudflared may still be running; please end it yourself")
	}
	return nil
}

// watch runs the conversation on this computer until sharing must end.
func watch(ctx context.Context, gate *Gate, lines <-chan string, closed <-chan struct{}) (why string) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := waitingForCode
	for {
		select {
		case <-gate.Asked:
			last = waitingForNumber
			fmt.Println("\nSomebody used the code. Your AI now gives you a 6-digit number in your own chat with it.")
			fmt.Println("If your AI has no number for you, press Ctrl+C: a stranger has the code.")
			fmt.Print("Type the number from your AI to let it read this folder: ")
		case line, open := <-lines:
			if !open {
				if gate.Stage() != paired {
					return "nobody can type here, so nobody can be let in."
				}
				lines = nil
				continue
			}
			if last != waitingForNumber { // Nothing was asked yet.
				continue
			}
			switch gate.Approve(line) {
			case paired:
				last = paired
				fmt.Println("Paired. Everything it reads is listed below.")
			case waitingForNumber:
				fmt.Print("That is not the number. Try again: ")
			case ended:
				return "the number was wrong or too late."
			}
		case <-tick.C:
			if gate.Stage() == ended {
				if last == waitingForCode {
					return "nobody used the code in time."
				}
				return "time is up."
			}
		case <-closed:
			return "the tunnel closed."
		case <-ctx.Done():
			return "you stopped it."
		}
	}
}

func run() error {
	minutes := flag.Int("minutes", 60, "how long the connection may last, 1 to 480")
	local := flag.Bool("no-tunnel", false, "stay on this computer (for testing)")
	version := flag.Bool("version", false, "show the version")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, "Share a folder:  pocketlink [options] FOLDER\nOn the AI side:  pocketlink pair URL   (reads the code from standard input)\n                 pocketlink call TOOL [JSON]\n                 pocketlink forget\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	switch {
	case *version:
		fmt.Println("pocketlink", appVersion)
		return nil
	case len(args) == 1 && args[0] == "forget":
		return forget()
	case len(args) == 2 && args[0] == "pair":
		return pair(args[1], os.Stdin)
	case len(args) == 2 && args[0] == "call":
		return call(args[1], "{}")
	case len(args) == 3 && args[0] == "call":
		return call(args[1], args[2])
	case len(args) == 1 && *minutes >= 1 && *minutes <= 480:
		return share(args[0], *minutes, *local)
	}
	flag.Usage()
	os.Exit(2)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pocketlink:", clean(err.Error()))
		os.Exit(1)
	}
}
