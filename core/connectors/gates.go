package connectors

import (
	"context"
	"sync"
)

type gates struct {
	mu     sync.Mutex
	byName map[string]*gate
}

type gate struct {
	turn   sync.Mutex
	mu     sync.Mutex
	cancel context.CancelFunc
}

func newGates() *gates {
	return &gates{byName: make(map[string]*gate)}
}

func (g *gates) of(name string) *gate {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, known := g.byName[name]
	if !known {
		entry = &gate{}
		g.byName[name] = entry
	}
	return entry
}

func (k *gate) arm(cancel context.CancelFunc) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.cancel = cancel
}

func (k *gate) disarm() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.cancel = nil
}

func (k *gate) interrupt() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cancel != nil {
		k.cancel()
	}
}
