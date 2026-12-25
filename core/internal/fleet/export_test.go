package fleet

import (
	"maps"
	"slices"
)

const WatchEvery = watchEvery

func (w *Watch) Remembered() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Sorted(maps.Keys(w.memories))
}

func (p *Placement) Waiting(name string) int {
	p.queue.mu.Lock()
	defer p.queue.mu.Unlock()
	return len(p.queue.waiting[name])
}
