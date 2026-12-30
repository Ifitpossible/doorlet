package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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
	trouble time.Time // Since when it cannot be opened, or keeps closing.
}

// How long to insist on the same service after its tunnel closed. Another one
// means another domain, which an AI may not be allowed to reach. A tunnel that
// lives shorter than this counts as trouble too.
var patience = time.Minute // A variable for the tests.

// first tries all services in their order.
func (r *route) first(ctx context.Context) (*Tunnel, error) {
	for i, way := range r.ways {
		r.say("Opening a tunnel through " + way.by + " ...\n")
		tunnel, err := r.try(ctx, i)
		if err == nil || ctx.Err() != nil || i == len(r.ways)-1 {
			return tunnel, err
		}
		r.say("That did not work here (" + clean(err.Error()) + "). Trying the next service.\n")
	}
	return nil, errors.New("there is no service to try")
}

// again replaces a tunnel that closed: first the same service, later any.
func (r *route) again(ctx context.Context) (*Tunnel, error) {
	if r.open {
		r.open = false
		if r.trouble.IsZero() || time.Since(r.opened) >= patience {
			r.trouble = time.Now()
		}
	}
	last := r.now
	if time.Since(r.trouble) >= patience {
		for i := range r.ways {
			if i == last {
				continue
			}
			if tunnel, err := r.try(ctx, i); err == nil {
				r.trouble = time.Time{}
				return tunnel, nil
			}
		}
	}
	return r.try(ctx, last)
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
		tunnel.Stop()
		return nil, fmt.Errorf("%s opened a tunnel, but it does not lead to this computer", r.ways[i].by)
	case cannotTell:
		tunnel.Unseen = true
	}
	if ctx.Err() != nil {
		tunnel.Stop()
		return nil, ctx.Err()
	}
	r.now, r.open, r.opened = i, true, time.Now()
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
