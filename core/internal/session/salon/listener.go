// Package salon listens to the conversations a session follows, and hands every message a person
// writes there to the session.
package salon

import (
	"context"
	"log/slog"
	"maps"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
)

// Cursors remembers how far each salon has been read, across restarts.
type Cursors interface {
	Saved(kind, channel string) (cursor string, found bool)
	Settled(kind, channel string) []string
	Keep(kind, channel, cursor string, settled []string)
}

// Needs is what a listener relies on. Sources names the salons to read now, and Cursors is asked only
// for those the session chose. Held returns the messages of a salon that the session already holds and
// must not take twice. Take receives one message, and an error from it stops the reading of the salon.
// Behind reports a salon read from its start whose first batch is full, so with a backlog to answer.
type Needs struct {
	Sources func() []audience.Source
	Cursors Cursors
	Held    func(kind, channel string) []string
	Take    func(ctx context.Context, inbound contracts.Inbound, read *readledger.Entry) error
	Behind  func(channel string)
	After   func(delay time.Duration) <-chan time.Time
	Log     *slog.Logger
}

// Listener reads each salon of a session in its own goroutine. It is safe for concurrent use.
type Listener struct {
	needs Needs

	mu      sync.Mutex
	open    func(audience.Source) context.CancelFunc
	reading map[audience.Feed]context.CancelFunc
}

// New returns a listener that reads nothing until Start.
func New(needs Needs) *Listener {
	return &Listener{needs: needs, reading: make(map[audience.Feed]context.CancelFunc)}
}

// Start reads the salons until ctx is done. Only the first call counts.
func (l *Listener) Start(ctx context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open != nil {
		return
	}
	l.open = func(source audience.Source) context.CancelFunc { return l.read(ctx, source) }
	l.reconcile()
}

// Reconcile opens the salons that joined the sources and closes those that left them. It does nothing
// before Start.
func (l *Listener) Reconcile() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == nil {
		return
	}
	l.reconcile()
}

func (l *Listener) reconcile() {
	sources := l.needs.Sources()
	wanted := make(map[audience.Feed]bool, len(sources))
	for _, source := range sources {
		wanted[source.Feed] = true
	}
	maps.DeleteFunc(l.reading, func(feed audience.Feed, stop context.CancelFunc) bool {
		if wanted[feed] {
			return false
		}
		stop()
		return true
	})
	for _, source := range sources {
		if _, open := l.reading[source.Feed]; !open {
			l.reading[source.Feed] = l.open(source)
		}
	}
}
