package signinwait

import (
	"slices"
	"sync"
)

// Holds remembers, for each session, the servers its held turn waits for. It is safe for concurrent use.
type Holds struct {
	mu      sync.Mutex
	waiting map[string][]string
}

// NewHolds returns holds that hold no turn yet.
func NewHolds() *Holds {
	return &Holds{waiting: make(map[string][]string)}
}

// Hold records that the turn of session waits for servers, in the order they were asked.
func (h *Holds) Hold(session string, servers []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.waiting[session] = slices.Clone(servers)
}

// Refresh replaces the servers a held turn of session waits for. A turn that is not held stays unrecorded.
func (h *Holds) Refresh(session string, servers []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, held := h.waiting[session]; !held {
		return
	}
	h.waiting[session] = slices.Clone(servers)
}

// Release forgets the turn of session, which no longer waits.
func (h *Holds) Release(session string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.waiting, session)
}

// WaitingFor returns the first server the held turn of session waits for, and whether a turn is held.
func (h *Holds) WaitingFor(session string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	servers := h.waiting[session]
	if len(servers) == 0 {
		return "", false
	}
	return servers[0], true
}
