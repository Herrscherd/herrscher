package sessionstore

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Machines tells whether a project is on a machine, and holds a place on it.
type Machines interface {
	CheckProject(host, project string) error
	Ready(ctx context.Context, host string) (*state.HostSlot, error)
}

// Presence gives the sessions of Records to the keeper that runs them. Open makes a session reachable, and Claim takes
// the folder it runs in.
type Presence struct {
	Records  Records
	Machines Machines
	Claim    func(lifecycle.Session) (release func(), err error)
	Open     func(ctx context.Context, recorded state.Session) (presence.Room, error)
}

// Find returns the session named name.
func (p Presence) Find(name string) (presence.Session, bool) {
	recorded, found := p.Records.Store.FindSession(name)
	if !found {
		return presence.Session{}, false
	}
	return p.present(recorded), true
}

// FindAt returns the session named name as it runs once it takes up conversation.
func (p Presence) FindAt(name, conversation string) (presence.Session, bool) {
	recorded, found := p.Records.Store.FindSession(name)
	if !found {
		return presence.Session{}, false
	}
	recorded.ResumeToken, recorded.InterruptedTurn = conversation, ""
	return p.present(recorded), true
}

// All returns every recorded session.
func (p Presence) All() []presence.Session {
	recorded := p.Records.Store.SnapshotSessions()
	all := make([]presence.Session, 0, len(recorded))
	for index := range recorded {
		all = append(all, p.present(recorded[index]))
	}
	return all
}

func (p Presence) present(recorded state.Session) presence.Session {
	return presence.Session{
		Name:        recorded.Name,
		Incarnation: recorded.Incarnation,
		Archived:    recorded.Archived,
		Paused:      recorded.PausedReason,
		Bridge:      Supervised(recorded),
		Open:        func(ctx context.Context) (presence.Room, error) { return p.Open(ctx, recorded) },
	}
}

// KeepConversation records the conversation a session takes up, and forgets the turn that was cut short.
func (p Presence) KeepConversation(name, conversation string) error {
	return p.Records.write(func() error {
		return p.Records.Store.SetResumeTokenAndClearInterruptedTurn(name, conversation)
	})
}

// Hold records reason as why a session is paused, unless it is paused already.
func (p Presence) Hold(name string, reason pause.Reason) error {
	return p.Records.Hold(name, reason)
}

// Lift forgets reason when it is why a session is paused.
func (p Presence) Lift(name string, reason pause.Reason) error {
	return p.Records.Lift(name, reason)
}

// ClaimFolder takes the folder a session runs in.
func (p Presence) ClaimFolder(name string) (func(), error) {
	recorded, found := p.Records.Find(name)
	if !found {
		return nil, &roster.NotFoundError{Name: name}
	}
	return p.Claim(recorded)
}

// Reserve waits for a place on the machine of an archived session. One that is not archived still holds its own.
func (p Presence) Reserve(ctx context.Context, name string) (presence.Place, error) {
	recorded, found := p.Records.Store.FindSession(name)
	if !found {
		return nil, &roster.NotFoundError{Name: name}
	}
	if !recorded.Archived || recorded.Host == "" {
		return place{records: p.Records, name: name, slot: state.NoHostSlot()}, nil
	}
	if err := p.Machines.CheckProject(recorded.Host, recorded.Project); err != nil {
		return nil, err
	}
	slot, err := p.Machines.Ready(ctx, recorded.Host)
	if err != nil {
		return nil, err
	}
	return place{records: p.Records, name: name, slot: slot}, nil
}

type place struct {
	records Records
	name    string
	slot    *state.HostSlot
}

func (p place) Reopen() error {
	return p.records.write(func() error { return p.records.Store.ResumeSessionInSlot(p.name, p.slot) })
}

func (p place) Release() {
	p.slot.Release()
}
