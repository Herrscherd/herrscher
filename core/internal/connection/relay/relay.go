// Package relay ends or renews the leases the key proxy lends to the sessions, and journals the calls made on them.
package relay

import (
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

// Hub reaches the key proxy of the daemon. Without one it lends nothing, so it has nothing to end.
type Hub struct {
	proxy   *keyproxy.Proxy
	journal *connlog.Store
}

// New reaches the running proxy, nil when none runs, and the journal of its calls.
func New(proxy *keyproxy.Proxy, journal *connlog.Store) *Hub {
	return &Hub{proxy: proxy, journal: journal}
}

// RenewSession extends the leases of a session.
func (h *Hub) RenewSession(session string) {
	if h.proxy != nil {
		h.proxy.RenewSession(session)
	}
}

// RevokeConnection ends every lease on a connection.
func (h *Hub) RevokeConnection(connID string) {
	if h.proxy != nil {
		h.proxy.RevokeConnection(connID)
	}
}

// RevokePerson ends the leases of a person on a connection, and returns how many there were.
func (h *Hub) RevokePerson(connID, person string) int {
	if h.proxy != nil {
		return h.proxy.RevokePerson(connID, person)
	}
	return 0
}

// Revoke ends the leases of a session, on one connection or on all of them when none is named, and returns how many there were.
func (h *Hub) Revoke(connID, session string) int {
	if h.proxy == nil {
		return 0
	}
	if connID == "" {
		return h.proxy.RevokeSession(session)
	}
	return h.proxy.RevokeLease(connID, session)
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
