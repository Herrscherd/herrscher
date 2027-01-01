package sessionstore

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/session/handover"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Handed gives the sessions of Store as one hands its work to another. A session that records no language speaks the one Language returns.
type Handed struct {
	Store    *state.State
	Language func() i18n.Language
}

// Find returns the session named name.
func (h Handed) Find(name string) (handover.Session, bool) {
	session, found := h.Store.FindSession(name)
	if !found {
		return handover.Session{}, false
	}
	return handover.Session{
		Name:       session.Name,
		Vendor:     session.Vendor,
		Account:    session.Account,
		Connection: session.Connection,
		Language:   session.LanguageOr(h.Language()),
	}, true
}

// Root returns the session at the top of the tree that holds name.
func (h Handed) Root(name string) string {
	return state.TreeRoot(h.Store.SnapshotSessions(), name)
}

// UseConnection records the connection the session named name launches on.
func (h Handed) UseConnection(name, connection string) error {
	return h.Store.SetSessionConnection(name, connection)
}
