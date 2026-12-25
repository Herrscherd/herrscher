// Package inflight counts the work under way and bounds the wait for it to end.
package inflight

import "sync"

// Group counts pieces of work and tells when none is left. The zero value is ready to use.
type Group struct {
	mu    sync.Mutex
	count int
	zero  chan struct{}
}

// Begin counts one more piece of work and returns the function that ends it.
func (g *Group) Begin() func() {
	g.mu.Lock()
	if g.count == 0 {
		g.zero = make(chan struct{})
	}
	g.count++
	g.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(g.finish)
	}
}

func (g *Group) finish() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.count--
	if g.count == 0 {
		close(g.zero)
	}
}

// Settled returns a channel closed once the work counted so far has ended.
func (g *Group) Settled() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.count == 0 {
		done := make(chan struct{})
		close(done)
		return done
	}
	return g.zero
}

// Pending returns how many pieces of work have not ended.
func (g *Group) Pending() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.count
}
