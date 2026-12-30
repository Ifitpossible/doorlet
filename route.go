package main

import (
	"context"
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
	say     func(string)
	now     int       // The one in use.
	failing time.Time // Since when the one in use cannot be opened again.
}

// How long to insist on the same service after its tunnel closed. Another one
// means another domain, which an AI may not be allowed to reach.
var patience = time.Minute // A variable for the tests.

// first tries all services in their order.
func (r *route) first(ctx context.Context) (*Tunnel, error) {
	var failures []error
	for i, way := range r.ways {
		r.say("Opening a tunnel through " + way.by + " ...\n")
		tunnel, err := r.try(ctx, i)
		if err == nil || ctx.Err() != nil {
			return tunnel, err
		}
		if i+1 < len(r.ways) {
			r.say("  " + clean(err.Error()) + "\n")
		}
		failures = append(failures, err)
	}
	return nil, failures[len(failures)-1]
}

// again replaces a tunnel that closed: first the same service, later any.
func (r *route) again(ctx context.Context) (*Tunnel, error) {
	tunnel, err := r.try(ctx, r.now)
	if err == nil {
		r.failing = time.Time{}
		return tunnel, nil
	}
	if r.failing.IsZero() {
		r.failing = time.Now()
	}
	if time.Since(r.failing) < patience {
		return nil, err
	}
	for i := range r.ways {
		if i == r.now {
			continue
		}
		if tunnel, err := r.try(ctx, i); err == nil {
			r.failing = time.Time{}
			return tunnel, nil
		}
	}
	return nil, err
}

func (r *route) try(ctx context.Context, i int) (*Tunnel, error) {
	tunnel, err := r.ways[i].open(ctx)
	if err != nil {
		return nil, err
	}
	switch lookFromOutside(ctx, tunnel.URL) {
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
	r.now = i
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
func lookFromOutside(ctx context.Context, url string) view {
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
				if string(start) == guideStart {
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
type doorway struct{ inside atomic.Pointer[http.Handler] }

func (d *doorway) open(handler http.Handler) { d.inside.Store(&handler) }

func (d *doorway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
