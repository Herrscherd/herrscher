// Package mcpview gives the recorded sessions as the MCP registry asks for them.
package mcpview

import (
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Sessions reads the sessions of Store.
type Sessions struct {
	Store *state.State
}

// Known returns an error when no session is named session.
func (s Sessions) Known(session string) error {
	if _, found := s.Store.FindSession(session); !found {
		return &roster.NotFoundError{Name: session}
	}
	return nil
}

// Person returns the person a session belongs to, and whether that session exists.
func (s Sessions) Person(session string) (string, bool) {
	recorded, found := s.Store.FindSession(session)
	return recorded.Person, found
}

// Holder returns the person of a session with the servers it keeps, and whether that session exists.
func (s Sessions) Holder(session string) (mcpregistry.Holder, bool) {
	recorded, found := s.Store.FindSession(session)
	if !found {
		return mcpregistry.Holder{}, false
	}
	return mcpregistry.Holder{
		Person: recorded.Person,
		Scope:  mcpregistry.Scope{Agent: recorded.Agent, Parent: recorded.Parent, Session: recorded.Name},
	}, true
}
