package host

import (
	"errors"
	"maps"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errHostReplaced = errors.New("host was removed or replaced while it was probed")

type hostIncarnations struct {
	mu          sync.Mutex
	generations map[string]uint64
}

func watchHostIncarnations(store *state.State) *hostIncarnations {
	incarnations := &hostIncarnations{generations: make(map[string]uint64)}
	store.OnHostRemoved(incarnations.removed)
	return incarnations
}

func (g *hostIncarnations) snapshot() map[string]uint64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return maps.Clone(g.generations)
}

func (g *hostIncarnations) of(name string) uint64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.generations[name]
}

func (g *hostIncarnations) removed(name string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.generations[name]++
}

func (g *hostIncarnations) replaced(name string, generation uint64) bool {
	return g.of(name) != generation
}

func (g *hostIncarnations) guard(name string, generation uint64, change func(*state.Host) error) func(*state.Host) error {
	return func(host *state.Host) error {
		if g.replaced(name, generation) {
			return errHostReplaced
		}
		return change(host)
	}
}
