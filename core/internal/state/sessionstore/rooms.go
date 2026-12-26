package sessionstore

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

// Hosts holds a place on a machine, by the name of its host, empty for this one. ReadyForSession offers the person another machine when that one is full.
type Hosts interface {
	Ready(ctx context.Context, host string) (*state.HostSlot, error)
	ReadyForSession(ctx context.Context, host, session, project string) (*state.HostSlot, error)
}

// Rooms holds places on the machines of Hosts for the sessions of Records.
type Rooms struct {
	Records Records
	Hosts   Hosts
}

// Keep returns the place a session that was not archived still holds.
func (r Rooms) Keep() lifecycle.Room {
	return room{records: r.Records, slot: state.NoHostSlot()}
}

// Take waits for a place for a new session.
func (r Rooms) Take(ctx context.Context, host, session, project string) (lifecycle.Room, error) {
	slot, err := r.Hosts.ReadyForSession(ctx, host, session, project)
	if err != nil {
		return nil, err
	}
	return room{records: r.Records, slot: slot}, nil
}

// TakeBack waits for a place for a session that was archived.
func (r Rooms) TakeBack(ctx context.Context, host string) (lifecycle.Room, error) {
	slot, err := r.Hosts.Ready(ctx, host)
	if err != nil {
		return nil, err
	}
	return room{records: r.Records, slot: slot}, nil
}

type room struct {
	records Records
	slot    *state.HostSlot
}

func (r room) Add(session lifecycle.Session) error {
	return r.records.write(func() error { return r.records.Store.AddSessionInSlot(recordOf(session), r.slot) })
}

func (r room) Resume(session string) error {
	return r.records.write(func() error { return r.records.Store.ResumeSessionInSlot(session, r.slot) })
}

func (r room) Release() {
	r.slot.Release()
}

// Supervisor runs the backend of a session, and gives it grace to stop by itself.
type Supervisor interface {
	StartWithin(session supervisor.Session, grace time.Duration) error
	StopWithin(name string, grace time.Duration) error
	RestartWithin(session supervisor.Session, grace time.Duration) error
}

// Processes runs the backends of the sessions of Store.
type Processes struct {
	Store      *state.State
	Supervisor Supervisor
}

// Start runs the backend of a session.
func (p Processes) Start(session string) error {
	return p.recorded(session, p.Supervisor.StartWithin)
}

// Stop ends the backend of a session.
func (p Processes) Stop(session string) error {
	return p.Supervisor.StopWithin(session, lifecycle.StopGrace)
}

// Restart runs the backend of a session anew, with what is recorded now.
func (p Processes) Restart(session string) error {
	return p.recorded(session, p.Supervisor.RestartWithin)
}

func (p Processes) recorded(session string, run func(supervisor.Session, time.Duration) error) error {
	found, listed := p.Store.FindSession(session)
	if !listed {
		return &roster.NotFoundError{Name: session}
	}
	return run(Supervised(found), lifecycle.StopGrace)
}
