// Package connectionview answers, from the stored state, what the connections and the connectors ask about people, sessions and schedules.
package connectionview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

// Rights returns the rights each person holds on the stored connections.
func Rights(store *state.State) *connection.Rights {
	return connection.NewRights(store, callers{people: accessview.Of(store), store: store})
}

type callers struct {
	people accessview.People
	store  *state.State
}

func (c callers) Caller(ctx context.Context) (connection.Caller, error) {
	principal := authz.PrincipalFrom(ctx)
	owner, err := c.people.Owns(principal)
	if err != nil {
		return connection.Caller{}, err
	}
	operator, err := c.people.Operates(principal)
	if err != nil {
		return connection.Caller{}, err
	}
	return connection.Caller{Person: c.people.Acting(principal), Session: principal.Session, Owner: owner, Operator: operator}, nil
}

func (c callers) Author(ctx context.Context) (string, error) {
	return c.people.Required(authz.PrincipalFrom(ctx))
}

func (c callers) Known(person string) bool {
	_, found := c.store.FindPerson(person)
	return found
}

func (c callers) PersonOfSession(session string) string {
	return c.store.PersonOfSession(session)
}
