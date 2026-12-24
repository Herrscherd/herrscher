package host

import (
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	relayLeaseTTL           = 24 * time.Hour
	connectionGatewayPrefix = "gateway:"
	connectionLogDir        = "connlog"
)

type relayOwner struct {
	Session string
	Person  string
}

type relayHub struct {
	mu      sync.Mutex
	proxy   *keyproxy.Proxy
	journal *connlog.Store
}

func (h *relayHub) attach(proxy *keyproxy.Proxy, journal *connlog.Store) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.proxy = proxy
	h.journal = journal
}

func (h *relayHub) running() *keyproxy.Proxy {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.proxy
}

func (h *relayHub) renewSession(session string) {
	if proxy := h.running(); proxy != nil {
		proxy.RenewSession(session)
	}
}

func (h *relayHub) RevokeConnection(connection string) {
	if proxy := h.running(); proxy != nil {
		proxy.RevokeConnection(connection)
	}
}

func (h *relayHub) RevokePerson(connection, person string) int {
	if proxy := h.running(); proxy != nil {
		return proxy.RevokePerson(connection, person)
	}
	return 0
}

func (h *relayHub) Revoke(connection, session string) int {
	proxy := h.running()
	if proxy == nil {
		return 0
	}
	if connection == "" {
		return proxy.RevokeSession(session)
	}
	return proxy.RevokeLease(connection, session)
}

func (h *relayHub) journalOf() *connlog.Store {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.journal
}

type callJournal struct {
	store *connlog.Store
	log   *slog.Logger
}

func (j callJournal) Record(call keyproxy.Call) {
	result, err := j.store.Append(call.Connection, call)
	if err != nil {
		j.log.Warn("connection journal write failed", "connection", call.Connection, "err", err)
		return
	}
	if result.RotationDeferred != nil {
		j.log.Warn("connection journal rotation deferred", "connection", call.Connection, "err", result.RotationDeferred)
	}
}

func daemonLease(connection string, owner relayOwner) keyproxy.Lease {
	return relayLease(connection, owner, contracts.LevelWrite)
}

func relayLease(connection string, owner relayOwner, level contracts.Level) keyproxy.Lease {
	return keyproxy.Lease{
		Connection: connection,
		Session:    owner.Session,
		Person:     owner.Person,
		Level:      level,
		TTL:        relayLeaseTTL,
	}
}
