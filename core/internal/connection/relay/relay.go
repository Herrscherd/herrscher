// Package relay ends or renews the leases the key proxy lends to the sessions, and journals the calls made on them.
package relay

import (
	"log/slog"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

// Hub reaches the key proxy of the daemon once it runs. Before that it lends nothing, so it has nothing to end.
type Hub struct {
	mu      sync.Mutex
	proxy   *keyproxy.Proxy
	journal *connlog.Store
}

// Attach gives the hub the running proxy, nil when none runs, and the journal of its calls.
func (h *Hub) Attach(proxy *keyproxy.Proxy, journal *connlog.Store) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.proxy = proxy
	h.journal = journal
}

func (h *Hub) running() *keyproxy.Proxy {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.proxy
}

// RenewSession extends the leases of a session.
func (h *Hub) RenewSession(session string) {
	if proxy := h.running(); proxy != nil {
		proxy.RenewSession(session)
	}
}

// RevokeConnection ends every lease on a connection.
func (h *Hub) RevokeConnection(connID string) {
	if proxy := h.running(); proxy != nil {
		proxy.RevokeConnection(connID)
	}
}

// RevokePerson ends the leases of a person on a connection, and returns how many there were.
func (h *Hub) RevokePerson(connID, person string) int {
	if proxy := h.running(); proxy != nil {
		return proxy.RevokePerson(connID, person)
	}
	return 0
}

// Revoke ends the leases of a session, on one connection or on all of them when none is named, and returns how many there were.
func (h *Hub) Revoke(connID, session string) int {
	proxy := h.running()
	if proxy == nil {
		return 0
	}
	if connID == "" {
		return proxy.RevokeSession(session)
	}
	return proxy.RevokeLease(connID, session)
}

func (h *Hub) journalled() *connlog.Store {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.journal
}

// Recorder writes each relayed call in the journal of its connection.
type Recorder struct {
	store *connlog.Store
	log   *slog.Logger
}

// NewRecorder writes the relayed calls to store.
func NewRecorder(store *connlog.Store, log *slog.Logger) Recorder {
	return Recorder{store: store, log: log}
}

// Record writes a call. A failure is logged, since the call itself is already answered.
func (r Recorder) Record(call keyproxy.Call) {
	result, err := r.store.Append(call.Connection, call)
	if err != nil {
		r.log.Warn("connection journal write failed", "connection", call.Connection, "err", err)
		return
	}
	if result.RotationDeferred != nil {
		r.log.Warn("connection journal rotation deferred", "connection", call.Connection, "err", result.RotationDeferred)
	}
}
