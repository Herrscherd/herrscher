package connectionview

import (
	"time"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
)

// Sessions reads what the connectors track of the stored sessions.
type Sessions struct {
	Store *state.State
}

// Held lists the sessions that have started once, with the session that opened each.
func (s Sessions) Held() []connectors.Held {
	sessions := s.Store.SnapshotSessions()
	held := make([]connectors.Held, 0, len(sessions))
	for index := range sessions {
		if sessions[index].Incarnation == "" {
			continue
		}
		held = append(held, connectors.Held{Name: sessions[index].Name, Incarnation: sessions[index].Incarnation, Parent: sessions[index].Parent})
	}
	return held
}

// Agenda reads the coming runs of the stored schedules.
type Agenda struct {
	Store *state.State
}

// Occupations lists at most limit runs between two instants, and reports whether there were more.
func (a Agenda) Occupations(from, until time.Time, limit int) ([]connector.Occupation, bool) {
	runs, capped := schedule.Runs(a.Store.SnapshotSchedules(), from, until, limit)
	occupations := make([]connector.Occupation, 0, len(runs))
	for _, run := range runs {
		occupations = append(occupations, connector.Occupation{Start: run.At, Title: run.Schedule, Origin: connector.OccupationOriginSchedule})
	}
	return occupations, capped
}

// ConnectorCallers tells the connectors who calls them. The store may be nil.
type ConnectorCallers struct {
	Store *state.State
}

// Caller describes a principal in the words of the connectors. Its worktree is given only when it is on this machine.
func (c ConnectorCallers) Caller(principal authz.Principal) (connectors.Caller, error) {
	operator, err := accessview.Of(c.Store).Operates(principal)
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
	held, found := c.find(principal.Session)
	if !found {
		return caller, nil
	}
	caller.Agent = held.Agent
	caller.Incarnation = held.Incarnation
	if held.Host == "" || held.Host == fleet.Local {
		caller.Worktree = held.Worktree
	}
	return caller, nil
}

// Incarnation returns the current incarnation of a session, empty when it is not stored.
func (c ConnectorCallers) Incarnation(session string) string {
	held, _ := c.find(session)
	return held.Incarnation
}

func (c ConnectorCallers) find(session string) (state.Session, bool) {
	if c.Store == nil {
		return state.Session{}, false
	}
	return c.Store.FindSession(session)
}

// Ownership records the person who enrolled an instance of a family as the owner of its connection.
type Ownership struct {
	Family string
	Store  *state.State
}

// CheckNew refuses an instance whose connection already belongs to someone else.
func (o Ownership) CheckNew(caller connectors.Caller, instance string) error {
	person, err := o.personOf(caller)
	if err != nil {
		return err
	}
	return o.Store.CheckNewConnection(connection.ID(o.Family, instance), person)
}

// Claim gives the connection of an instance to the person who enrolled it.
func (o Ownership) Claim(caller connectors.Caller, instance string, byDefault bool) error {
	person, err := o.personOf(caller)
	if err != nil {
		return err
	}
	return o.Store.AttachConnection(connection.ID(o.Family, instance), o.Family, person, byDefault)
}

func (o Ownership) personOf(caller connectors.Caller) (string, error) {
	if caller.Session == "" {
		return authz.LocalPersonID, nil
	}
	return accessview.Of(o.Store).Required(authz.SessionPrincipal(caller.Session))
}
