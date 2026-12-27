// Package daemonstore records what the operator chooses for the whole daemon.
package daemonstore

import (
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Ledger records the choices in Store, and tells Writes of each one while it is written.
type Ledger struct {
	Store  *state.State
	Writes *inflight.Writes
}

// HomeKinds returns the kinds of home an operator may choose.
func (Ledger) HomeKinds() []string {
	return home.KindsAnOperatorMaySet()
}

// RecordHome records the channel new sessions open under.
func (l Ledger) RecordHome(channel, kind string) error {
	end := l.Writes.Begin()
	defer end()
	return l.Store.SetHome(home.Ref{ID: channel, Type: kind})
}

// RecordSource records where the daemon is built from.
func (l Ledger) RecordSource(path string) error {
	end := l.Writes.Begin()
	defer end()
	return l.Store.SetSource(path)
}

// RecordLanguage records the language the operator reads.
func (l Ledger) RecordLanguage(tag string) error {
	end := l.Writes.Begin()
	defer end()
	return l.Store.SetOperatorLang(tag)
}
