package host

import (
	"context"
	"maps"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

type listeners struct {
	mu      sync.Mutex
	start   func(audience.Source) context.CancelFunc
	running map[audience.Feed]context.CancelFunc
}

func (l *listeners) Listen(sources func() []audience.Source, start func(audience.Source) context.CancelFunc) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.start = start
	l.running = make(map[audience.Feed]context.CancelFunc)
	l.reconcileLocked(sources())
}

func (l *listeners) Reconcile(sources func() []audience.Source) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.start == nil {
		return
	}
	l.reconcileLocked(sources())
}

func (l *listeners) reconcileLocked(sources []audience.Source) {
	wanted := make(map[audience.Feed]bool, len(sources))
	for _, source := range sources {
		wanted[source.Feed] = true
	}
	maps.DeleteFunc(l.running, func(feed audience.Feed, stop context.CancelFunc) bool {
		if wanted[feed] {
			return false
		}
		stop()
		return true
	})
	for _, source := range sources {
		if _, running := l.running[source.Feed]; !running {
			l.running[source.Feed] = l.start(source)
		}
	}
}
