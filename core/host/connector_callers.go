package host

import (
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type stateDirectory struct {
	store *state.State
}

func (d stateDirectory) Held() []connectors.Held {
	sessions := d.store.SnapshotSessions()
	held := make([]connectors.Held, 0, len(sessions))
	for index := range sessions {
		if sessions[index].Incarnation == "" {
			continue
		}
		held = append(held, connectors.Held{Name: sessions[index].Name, Incarnation: sessions[index].Incarnation, Parent: sessions[index].Parent})
	}
	return held
}

type connectorCallers struct {
	store *state.State
}

func (c connectorCallers) Caller(principal authz.Principal) (connectors.Caller, error) {
	return connectorCallerOf(c.store, principal)
}

func (c connectorCallers) Incarnation(session string) string {
	if c.store == nil {
		return ""
	}
	held, found := c.store.FindSession(session)
	if !found {
		return ""
	}
	return held.Incarnation
}

func connectorCallerOf(store *state.State, principal authz.Principal) (connectors.Caller, error) {
	operator, err := isOperatorPrincipal(store, principal)
	if err != nil {
		return connectors.Caller{}, err
	}
	if operator {
		return connectors.Operator(), nil
	}
	if principal.Session == "" {
		return connectors.Caller{}, nil
	}
	caller := connectors.Caller{Session: principal.Session}
	if store == nil {
		return caller, nil
	}
	if sess, ok := store.FindSession(principal.Session); ok {
		caller.Agent = sess.Agent
		caller.Incarnation = sess.Incarnation
		if sess.Host == "" || sess.Host == fleet.Local {
			caller.Worktree = sess.Worktree
		}
	}
	return caller, nil
}

func isOperatorPrincipal(store *state.State, principal authz.Principal) (bool, error) {
	holder, err := heldBy(principal, store)
	if err != nil {
		return false, err
	}
	return holder == authz.Human(authz.RoleOwner) || holder == authz.Human(authz.RoleOperator), nil
}

type connectorOwnership struct {
	family string
	store  *state.State
}

func (o connectorOwnership) personOf(caller connectors.Caller) (string, error) {
	if caller.Session == "" {
		return authz.LocalPersonID, nil
	}
	return requiredPersonOf(o.store, authz.SessionPrincipal(caller.Session))
}

func (o connectorOwnership) CheckNew(caller connectors.Caller, instance string) error {
	person, err := o.personOf(caller)
	if err != nil {
		return err
	}
	return o.store.CheckNewConnection(connection.ID(o.family, instance), person)
}

func (o connectorOwnership) Claim(caller connectors.Caller, instance string, byDefault bool) error {
	person, err := o.personOf(caller)
	if err != nil {
		return err
	}
	return o.store.AttachConnection(connection.ID(o.family, instance), o.family, person, byDefault)
}
