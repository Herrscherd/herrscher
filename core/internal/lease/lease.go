// Package lease ties a key grant to the lifetime of the backend it serves.
package lease

import (
	"sync"

	"github.com/Herrscherd/herrscher-contracts/backend"
)

type leased struct {
	backend.Backend

	once    *sync.Once
	release func()
}

// Wrap returns backend with release run once, when it is closed.
func Wrap(engine backend.Backend, release func()) backend.Backend {
	return &leased{Backend: engine, once: &sync.Once{}, release: release}
}

func (l *leased) Close() error {
	err := l.Backend.Close()
	l.once.Do(l.release)
	return err
}

// Unwrap returns the backend a Wrap call wrapped, or backend itself.
func Unwrap(engine backend.Backend) backend.Backend {
	if wrapped, ok := engine.(*leased); ok {
		return wrapped.Backend
	}
	return engine
}
