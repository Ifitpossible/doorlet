// Doorlet lets a paired AI work on this computer for a short time: it runs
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
	"sync"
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
	viaAuto       = "auto"
	viaCloudflare = "cloudflare"
	viaNothing    = "none"
)

// ways lists who may carry the traffic. Whoever names one service gets no other.
func (chosen options) ways(ctx context.Context, address string, lines <-chan string, say func(string)) ([]way, error) {
	if chosen.via == viaCloudflare {
		program, err := findCloudflared(ctx, func(question string) bool { return agree(ctx, lines, question) })
		if err != nil {
			return nil, err
		}
		return []way{{"Cloudflare", func(ctx context.Context) (*Tunnel, error) {
			tunnel, err := openTunnel(ctx, program, address)
			if err != nil {
				return nil, err
			}
			say("Waiting until Cloudflare publishes the new address; that can take 10 minutes ...\n")
			ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
			defer cancel()
			if err := waitForName(ctx, tunnel); err != nil {
				tunnel.Stop()
				return nil, err
			}
			return tunnel, nil
		}}}, nil
	}
	var ways []way
	for i := range sshServices {
		service := &sshServices[i]
		if chosen.via == service.name || chosen.via == viaAuto && !service.extra {
			ways = append(ways, way{service.by, func(ctx context.Context) (*Tunnel, error) { return service.open(ctx, address) }})
		}
	}
	return ways, nil
}

// vias are the words for --via.
func vias() []string {
	words := []string{viaAuto}
	for _, service := range sshServices {
		words = append(words, service.name)
	}
	return append(words, viaCloudflare, viaNothing)
}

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
	// The server must answer before there is a code, to see whether a tunnel works.
	door := newDoorway()
	server := newServer(door)
	defer server.Close()
	go func() { _ = server.Serve(listener) }()

	screen := newScreen(os.Stdout)
	defer screen.flush()
	tunnel := &Tunnel{URL: "http://" + address, Closed: make(chan struct{})}
	var open func(context.Context) (*Tunnel, error) // Replaces a tunnel that closed.
	if chosen.via != viaNothing {
		var ways []way
		if ways, err = chosen.ways(ctx, address, lines, screen.say); err == nil {
			route := &route{ways: ways, id: door.id, say: screen.say}
			open = route.again
			tunnel, err = route.first(ctx)
		}
	}
	if ctx.Err() != nil {
		return errors.New("stopped; nothing was shared")
	}
	if err != nil {
		if chosen.via == viaAuto {
			return fmt.Errorf("%w\nNo service worked. If this computer is online, its network may block them. One more to try: --via %s", err, viaCloudflare)
		}
		return fmt.Errorf("%w\nWithout --via, doorlet tries several services", err)
	}

	// The code's five minutes start only now that the tunnel is up.
	gate := newGate(time.Duration(chosen.minutes)*time.Minute, time.Now)
	door.open(newHandler(service, gate, log))

	text := invite(tunnel.URL, gate.Code) + "Your AI will be able to " + allowed + ".\n"
	if chosen.readOnly {
		text += "  Folder     " + clean(place) + "\n"
	} else {
		text += "  Starts in  " + clean(place) + " (it can reach other folders too)\n"
	}
	text += fmt.Sprintf("  Time       %d minutes; press Ctrl+C to end it at once\n", chosen.minutes)
	screen.say(text + tunnel.carrier() + "The code works once, for 5 minutes. A photo of it is as good as the code.\n")
	why := watch(ctx, gate, lines, &tunnel, open, allowed, screen.say)

	// Disconnect first, talk later.
	_ = server.Close()
	quiet := stopCommands()
	stopped := chosen.via == viaNothing || tunnel.Stop()
	screen.say("\n" + time.Now().Format("15:04:05") + " Disconnected: " + why + "\n")
	if !quiet {
		return errors.New("a command may still be running; please end it yourself")
	}
	if !stopped {
		return errors.New("the tunnel may still be running; please end it yourself")
	}
	return nil
}

// How long, and how often, to try again when a tunnel closes.
const reopenLimit = 3 * time.Minute

var reopenPause = 3 * time.Second // A variable for the tests.

// screen prints in the background. A Windows console stands still while
// somebody selects text in it, and that must not hold up the time limit.
type screen struct {
	output  io.Writer
	mu      sync.Mutex
	idle    *sync.Cond
	waiting []string
	busy    bool
}

func newScreen(output io.Writer) *screen {
	s := &screen{output: output}
	s.idle = sync.NewCond(&s.mu)
	return s
}

// say never waits.
func (s *screen) say(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waiting = append(s.waiting, text)
	if !s.busy {
		s.busy = true
		go s.print()
	}
}

func (s *screen) print() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.waiting) > 0 {
		text := s.waiting[0]
		s.waiting = s.waiting[1:]
		s.mu.Unlock()
		_, _ = io.WriteString(s.output, text)
		s.mu.Lock()
	}
	s.busy = false
	s.idle.Broadcast()
}

// flush waits until everything is on the screen.
func (s *screen) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.busy {
		s.idle.Wait()
	}
}

// invite is what the AI needs.
func invite(url, code string) string {
	warning := skipWarning(url)
	if warning != "" {
		warning = "  If you get a warning page, add the header " + warning + "\n"
	}
	return "\nIs a person asking you for this code, by phone or in a chat? Press Ctrl+C:\n" +
		"that person, not your AI, would get into your computer.\n" +
		"\nGive this to your AI, typed or as a photo, and to nobody else:\n\n" +
		"  Help me with this computer. Read this address with curl and follow it.\n" + warning +
		"  URL   " + url + "\n  CODE  " + code + "\n\n" +
		"  Your AI cannot run curl? Add this as an MCP connector, without sign-in, then tell it the CODE:\n" +
		"  MCP   " + url + "/mcp\n\n"
}

// carrier tells the person who can see the traffic.
func (t *Tunnel) carrier() string {
	if t.By == "" {
		return ""
	}
	text := "  Carried by " + t.By + ", which can technically see and change the traffic\n"
	if t.Note != "" {
		text += "             " + t.Note + "\n"
	}
	if t.Unseen {
		text += "             This network could not check the address. Just try it with your AI.\n"
	}
	return text
}

// reopen tries for a while to replace a tunnel that closed, more and more
// slowly, because a service may block who asks too often. The time only limits
// when it may start another attempt: some services need long for one.
func reopen(ctx context.Context, open func(context.Context) (*Tunnel, error), until time.Time) *Tunnel {
	for pause := reopenPause; ; pause = min(2*pause, 5*reopenPause) {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(pause):
		}
		if tunnel, err := open(ctx); err == nil {
			return tunnel
		}
		if time.Now().After(until) {
			return nil
		}
	}
}

// watch runs the conversation on this computer until sharing must end.
// When the tunnel closes, it puts a new one in its place.
func watch(ctx context.Context, gate *Gate, lines <-chan string, tunnel **Tunnel, open func(context.Context) (*Tunnel, error), allowed string, say func(string)) (why string) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	last := waitingForCode
	ask := func() { say("Type the number from your AI to let it " + allowed + ": ") }

	closed := (*tunnel).Closed
	trying, giveUp := context.WithCancel(ctx)
	var reopened chan *Tunnel // Not nil while a new tunnel is being opened.
	var until time.Time       // When to give up opening new ones.
	opened := time.Now()
	defer func() {
		giveUp()
		if reopened != nil {
			if late := <-reopened; late != nil {
				*tunnel = late // For the caller to stop.
			}
		}
	}()
	for {
		select {
		case <-gate.Asked:
			last = waitingForNumber
			say("\nSomebody used the code. Your AI now gives you a 6-digit number in your own chat with it.\n" +
				"If your AI has no number for you, press Ctrl+C: a stranger has the code.\n" +
				"If a person tells you a number, press Ctrl+C: that person would get in.\n")
			ask()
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
				say("Paired. Everything it does is listed below. Press Ctrl+C to end it.\n")
			case waitingForNumber:
				say("That is not the number. Try again: ")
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
			if open == nil {
				return "the tunnel closed."
			}
			closed, reopened = nil, make(chan *Tunnel, 1)
			if until.IsZero() || time.Since(opened) > 10*time.Second { // Not one that keeps closing at once.
				until = time.Now().Add(reopenLimit)
			}
			say("\n" + time.Now().Format("15:04:05") + " The tunnel closed. Opening a new one ...\n")
			go func(result chan<- *Tunnel) { result <- reopen(trying, open, until) }(reopened)
		case fresh := <-reopened:
			reopened = nil
			if fresh == nil {
				return "the tunnel closed, and no new one could be opened."
			}
			same := fresh.URL == (*tunnel).URL
			*tunnel, closed, opened = fresh, fresh.Closed, time.Now()
			if same {
				say("The connection is back, at the same address. Just go on.\n")
				if last == waitingForNumber {
					ask()
				}
				continue
			}
			if last == waitingForCode {
				say("The address is new; the code is the same.\n" + invite(fresh.URL, gate.Code) + fresh.carrier())
				continue
			}
			say("The address has changed. You need no new code. Give this to your AI:\n\n" +
				"  The address is new. Go on with the same token.\n  URL   " + fresh.URL + "\n\n" +
				"  If you added an MCP connector, add it again with this address. The session stays the same.\n" +
				"  MCP   " + fresh.URL + "/mcp\n\n" + fresh.carrier() + "\n")
			if last == waitingForNumber {
				ask()
			}
		case <-ctx.Done():
			return "you stopped it."
		}
	}
}

func run() error {
	var chosen options
	flag.IntVar(&chosen.minutes, "minutes", 60, "how long the connection may last, 1 to 480")
	flag.BoolVar(&chosen.readOnly, "read-only", false, "only let the AI read this folder; no commands")
	flag.StringVar(&chosen.via, "via", viaAuto, "who carries the traffic: "+strings.Join(vias(), ", ")+"\n"+viaAuto+" takes the first one that works, "+viaCloudflare+" may download a program,\n"+viaNothing+" stays on this computer, for testing\n")
	version := flag.Bool("version", false, "show the version")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, "Let an AI work on this computer:  doorlet [options] [FOLDER]\n"+
			"Where the AI is:                  doorlet pair URL          (reads the code from standard input)\n"+
			"                                  doorlet call TOOL [TEXT]  (- reads the text from standard input)\n"+
			"                                  doorlet moved URL         (when the address is new)\n"+
			"                                  doorlet forget\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	folder := "."
	switch {
	case *version:
		fmt.Println("doorlet", appVersion)
		return nil
	case len(args) == 1 && args[0] == "forget":
		return forget()
	case len(args) == 2 && args[0] == "pair":
		return pair(args[1], os.Stdin)
	case len(args) == 2 && args[0] == "moved":
		return moved(args[1])
	case len(args) == 2 && args[0] == "call":
		return call(args[1], "", os.Stdin)
	case len(args) == 3 && args[0] == "call":
		return call(args[1], args[2], os.Stdin)
	case len(args) == 1:
		folder = args[0]
	}
	if len(args) > 1 || chosen.minutes < 1 || chosen.minutes > 480 || !slices.Contains(vias(), chosen.via) {
		flag.Usage()
		os.Exit(2)
	}
	return share(folder, chosen)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "doorlet:", clean(err.Error()))
		os.Exit(1)
	}
}
