package main

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// way is one service that can carry the traffic.
type way struct {
	by   string
	open func(context.Context) (*Tunnel, error)
}

// route opens tunnels. If one service does not work, it takes the next.
type route struct {
	ways    []way
	id      string // Proves that an address leads to this very program.
	say     func(string)
	now     int       // The one in use.
	open    bool      // Whether its tunnel was open when we last heard of it.
	opened  time.Time // When that tunnel opened.
	shaky   bool      // Whether that tunnel closed again soon.
	seen    bool      // Whether this network could check that tunnel.
	trouble time.Time // Since when it cannot be opened, or keeps closing.
}

// How long to insist on the same service after its tunnel closed. Another one
// means another domain, which an AI may not be allowed to reach. A tunnel that
// lives shorter than this counts as trouble too.
var patience = time.Minute // A variable for the tests.

// first tries all services in their order.
func (r *route) first(ctx context.Context) (*Tunnel, error) {
	order := make([]int, len(r.ways))
	for i := range order {
		order[i] = i
	}
	return r.pick(ctx, order, r.say)
}

// again replaces a tunnel that closed: first the same service, later any.
func (r *route) again(ctx context.Context) (*Tunnel, error) {
	if r.open {
		r.open, r.shaky = false, time.Since(r.opened) < patience
		if r.trouble.IsZero() || !r.shaky {
			r.trouble = time.Now()
		}
	}
	last := r.now
	if time.Since(r.trouble) < patience {
		tunnel, err := r.try(ctx, last)
		if err != nil {
			return nil, err
		}
		if tunnel.Unseen && r.seen && len(r.ways) > 1 {
			tunnel.Stop()
			return nil, errors.New(r.ways[last].by + " opened a tunnel, but it does not answer")
		}
		return r.use(last, tunnel), nil
	}
	var order []int
	for i := range r.ways {
		if i != last {
			order = append(order, i)
		}
	}
	// Perhaps the whole network was away. Then the same service is as good as before.
	if r.shaky {
		order = append(order, last)
	} else {
		order = append([]int{last}, order...)
	}
	tunnel, err := r.pick(ctx, order, func(string) {})
	if err == nil && r.now != last {
		r.trouble = time.Time{}
	}
	return tunnel, err
}

// pick takes the first of these services that works. If this network cannot
// show whether one works, that one waits until no other does.
func (r *route) pick(ctx context.Context, order []int, say func(string)) (*Tunnel, error) {
	var spare *Tunnel
	var spareWay int
	failure := errors.New("no tunnel stayed open")
	for n, i := range order {
		say("Opening a tunnel through " + r.ways[i].by + " ...\n")
		tunnel, err := r.try(ctx, i)
		problem := "This network could not check the address."
		switch {
		case err != nil:
			failure, problem = err, "That did not work here ("+clean(err.Error())+")."
		case !tunnel.Unseen:
			if spare != nil {
				spare.Stop()
			}
			return r.use(i, tunnel), nil
		case spare == nil || spare.ended():
			if spare != nil {
				spare.Stop()
			}
			spare, spareWay = tunnel, i
		default:
			tunnel.Stop()
		}
		if ctx.Err() != nil {
			failure = ctx.Err()
			break
		}
		if n < len(order)-1 {
			say(problem + " Trying the next service.\n")
		}
	}
	if spare == nil {
		return nil, failure
	}
	if ctx.Err() != nil || spare.ended() {
		spare.Stop()
		return nil, failure
	}
	return r.use(spareWay, spare), nil
}

func (r *route) use(i int, tunnel *Tunnel) *Tunnel {
	r.now, r.open, r.opened, r.seen = i, true, time.Now(), !tunnel.Unseen
	return tunnel
}

func (r *route) try(ctx context.Context, i int) (*Tunnel, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	tunnel, err := r.ways[i].open(ctx)
	if err != nil {
		return nil, err
	}
	switch lookFromOutside(ctx, tunnel.URL, r.id) {
	case leadsElsewhere:
		err = errors.New(r.ways[i].by + " opened a tunnel, but it does not lead to this computer")
	case cannotTell:
		tunnel.Unseen = true
	}
	if tunnel.ended() {
		err = errors.New(r.ways[i].by + " opened a tunnel, but closed it at once")
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		tunnel.Stop()
		return nil, err
	}
	return tunnel, nil
}

type view int

const (
	leadsHere view = iota
	leadsElsewhere
	cannotTell // This network may block the address, while the AI can reach it.
)

var lookPause = 2 * time.Second // A variable for the tests.

// lookFromOutside asks the public address for our own guide, as an AI will.
func lookFromOutside(ctx context.Context, url, id string) view {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	seen := cannotTell
	for range 4 {
		if request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil); err == nil {
			if name, value, ok := strings.Cut(skipWarning(url), ": "); ok {
				request.Header.Set(name, value)
			}
			if reply, err := client.Do(request); err == nil {
				start, _ := io.ReadAll(io.LimitReader(reply.Body, int64(len(guideStart))))
				reply.Body.Close()
				if string(start) == guideStart && reply.Header.Get(idHeader) == id {
					return leadsHere
				}
				seen = leadsElsewhere
			}
		}
		select {
		case <-ctx.Done():
			return seen
		case <-time.After(lookPause):
		}
	}
	return seen
}

// doorway shows only the public guide, until there is a code that opens more.
type doorway struct {
	id     string // Only shows that it is this program that answers. Not a secret.
	inside atomic.Pointer[http.Handler]
}

const idHeader = "Doorlet-Id"

func newDoorway() *doorway { return &doorway{id: rand.Text()} }

func (d *doorway) open(handler http.Handler) { d.inside.Store(&handler) }

func (d *doorway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(idHeader, d.id)
	if handler := d.inside.Load(); handler != nil {
		(*handler).ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodGet || r.URL.Path != "/" {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, guide(r.Host))
}
