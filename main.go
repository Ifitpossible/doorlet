// Pocketlink lets a paired AI work on this computer for a short time: it runs
// commands with the rights of whoever started it, or only reads one folder.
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
	"path/filepath"
	"slices"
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

type options struct {
	minutes  int
	readOnly bool
	via      string
}

const (
	viaPinggy     = "pinggy"
	viaCloudflare = "cloudflare"
	viaNothing    = "none"
)

func share(name string, chosen options) error {
	log := func(text string) { fmt.Println(time.Now().Format("15:04:05"), text) }
	var service Service
	var place, allowed string
	stopCommands := func() bool { return true }
	if chosen.readOnly {
		folder, err := openFolder(name)
		if err != nil {
			return err
		}
		service, place, allowed = folder.service(log), folder.Path, "read this folder"
	} else {
		full, err := filepath.Abs(name)
		if err != nil {
			return err
		}
		if info, err := os.Stat(full); err != nil {
			return err
		} else if !info.IsDir() {
			return errors.New("that is not a folder")
		}
		commands := newCommands(full, log)
		service, place, stopCommands = commands.service(), full, commands.Stop
		allowed = "run any command on this computer as " + userName()
	}
	// Without this, a closed output would end the program before it cleans up.
	// Not signal.Ignore: the commands would inherit that, and never end in "yes | head".
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	lines := readLines(os.Stdin)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	address := listener.Addr().String()
	tunnel, seenBy := &Tunnel{URL: "http://" + address, Closed: make(chan struct{})}, ""
	switch chosen.via {
	case viaPinggy:
		fmt.Println("Opening a tunnel through pinggy.io ...")
		seenBy = "pinggy.io"
		tunnel, err = openPinggy(ctx, address)
	case viaCloudflare:
		var program string
		program, err = findCloudflared(ctx, func(question string) bool { return agree(ctx, lines, question) })
		if err == nil {
			fmt.Println("Opening a tunnel through Cloudflare ...")
			seenBy = "Cloudflare"
			tunnel, err = openTunnel(ctx, program, address)
		}
	}
	if ctx.Err() != nil {
		return errors.New("stopped; nothing was shared")
	}
	if err != nil {
		// Never switch by itself: the person decides who carries the traffic.
		other := map[string]string{viaPinggy: viaCloudflare, viaCloudflare: viaPinggy}[chosen.via]
		return fmt.Errorf("%w\nIf you may use another service on this network, try: --via %s", err, other)
	}

	// The code's five minutes start only now that the tunnel is up.
	gate := newGate(time.Duration(chosen.minutes)*time.Minute, time.Now)
	server := newServer(newHandler(service, gate, log))
	go func() { _ = server.Serve(listener) }()

	fmt.Printf("\nGive this to your AI, typed or as a photo, and to nobody else:\n\n"+
		"  Help me with this computer. Read this address with curl and follow it.\n  URL   %s\n  CODE  %s\n\n", tunnel.URL, gate.Code)
	fmt.Printf("Your AI will be able to %s.\n", allowed)
	fmt.Printf("  Folder     %s\n  Time       %d minutes; press Ctrl+C to end it at once\n", clean(place), chosen.minutes)
	if seenBy != "" {
		fmt.Printf("  Carried by %s, which can technically see and change the traffic\n", seenBy)
	}
	fmt.Println("The code works once, for 5 minutes. A photo of it is as good as the code.")
	why := watch(ctx, gate, lines, tunnel.Closed, allowed)

	// Disconnect first, talk later.
	_ = server.Close()
	quiet := stopCommands()
	stopped := chosen.via == viaNothing || tunnel.Stop()
	fmt.Println("\nDisconnected: " + why)
	if !quiet {
		return errors.New("a command may still be running; please end it yourself")
	}
	if !stopped {
		return errors.New("the tunnel may still be running; please end it yourself")
	}
	return nil
}

// watch runs the conversation on this computer until sharing must end.
func watch(ctx context.Context, gate *Gate, lines <-chan string, closed <-chan struct{}, allowed string) (why string) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := waitingForCode
	for {
		select {
		case <-gate.Asked:
			last = waitingForNumber
			fmt.Println("\nSomebody used the code. Your AI now gives you a 6-digit number in your own chat with it.")
			fmt.Println("If your AI has no number for you, press Ctrl+C: a stranger has the code.")
			fmt.Print("Type the number from your AI to let it " + allowed + ": ")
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
				fmt.Println("Paired. Everything it does is listed below. Press Ctrl+C to end it.")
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
	var chosen options
	flag.IntVar(&chosen.minutes, "minutes", 60, "how long the connection may last, 1 to 480")
	flag.BoolVar(&chosen.readOnly, "read-only", false, "only let the AI read this folder; no commands")
	flag.StringVar(&chosen.via, "via", viaPinggy, "who carries the traffic: "+viaPinggy+", "+viaCloudflare+" (may download cloudflared)\nor "+viaNothing+" (stay on this computer, for testing)")
	version := flag.Bool("version", false, "show the version")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, "Let an AI work on this computer:  pocketlink [options] [FOLDER]\n"+
			"Where the AI is:                  pocketlink pair URL          (reads the code from standard input)\n"+
			"                                  pocketlink call TOOL [TEXT]  (- reads the text from standard input)\n"+
			"                                  pocketlink forget\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	folder := "."
	switch {
	case *version:
		fmt.Println("pocketlink", appVersion)
		return nil
	case len(args) == 1 && args[0] == "forget":
		return forget()
	case len(args) == 2 && args[0] == "pair":
		return pair(args[1], os.Stdin)
	case len(args) == 2 && args[0] == "call":
		return call(args[1], "", os.Stdin)
	case len(args) == 3 && args[0] == "call":
		return call(args[1], args[2], os.Stdin)
	case len(args) == 1:
		folder = args[0]
	}
	if len(args) > 1 || chosen.minutes < 1 || chosen.minutes > 480 || !slices.Contains([]string{viaPinggy, viaCloudflare, viaNothing}, chosen.via) {
		flag.Usage()
		os.Exit(2)
	}
	return share(folder, chosen)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "pocketlink:", clean(err.Error()))
		os.Exit(1)
	}
}
