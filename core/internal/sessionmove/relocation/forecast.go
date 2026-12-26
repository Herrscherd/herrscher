package relocation

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

// Forecast tells what a move would do if it were asked now. Refusal is why it may not run, and AfterTurn says it would wait
// for the end of the turn in progress. Uncommitted and ApprovalPending are read only for a caller who may act on the
// session; Uncommitted is nil when it could not be read, or when the session runs on another machine.
type Forecast struct {
	Refusal         error
	AfterTurn       bool
	Resumes         bool
	Uncommitted     *sessionmove.Uncommitted
	ApprovalPending bool
	Agent           *Agent
	Awaited         *Awaiting
}

// Agent is the backend of a session and its account as the destination host reads them.
type Agent struct {
	Name             string `json:"name"`
	Installed        *bool  `json:"installed,omitempty"`
	Account          string `json:"account,omitempty"`
	AccountAvailable *bool  `json:"accountAvailable,omitempty"`
}

// Awaiting is the wait for the turn in progress, whose Remaining is an estimate only when Estimated is true.
type Awaiting struct {
	Session   string
	Remaining time.Duration
	Estimated bool
}

// Check goes through the refusals of Move without moving anything.
func (m *Mover) Check(ctx context.Context, request Request) Forecast {
	session, err := m.writable(ctx, request.Session)
	if err != nil {
		return Forecast{Refusal: err}
	}
	forecast := m.foresee(ctx, session, request)
	forecast.Resumes = forecast.Refusal == nil && session.resumable()
	forecast.Uncommitted = m.uncommitted(ctx, session)
	forecast.ApprovalPending = m.needs.ApprovalPending(session.Name)
	forecast.Agent = m.agent(ctx, session, request.Host)
	if forecast.AfterTurn {
		forecast.Awaited = m.awaiting(session.Name)
	}
	return forecast
}

func (m *Mover) foresee(ctx context.Context, session Session, request Request) Forecast {
	if err := m.check(session, request.Host); err != nil {
		return Forecast{Refusal: err}
	}
	if request.Caller == session.Name {
		return Forecast{AfterTurn: true, Refusal: m.postponed.refusal(session.Name)}
	}
	release, idle := m.needs.Sessions.ClaimIdle(session.Name)
	switch {
	case idle:
		release()
	case request.Wait:
		return Forecast{AfterTurn: true}
	default:
		return Forecast{Refusal: ErrBusy}
	}
	_, leave, err := m.place(ctx, session, request.Host)
	if err != nil {
		return Forecast{Refusal: err}
	}
	leave()
	return Forecast{}
}

func (m *Mover) uncommitted(ctx context.Context, session Session) *sessionmove.Uncommitted {
	if session.Host != "" || session.Worktree == "" {
		return nil
	}
	carried, err := m.needs.Uncommitted(ctx, session.Worktree)
	if err != nil {
		return nil
	}
	return &carried
}

func (m *Mover) agent(ctx context.Context, session Session, host string) *Agent {
	found, ok := m.needs.Hosts.AgentOn(ctx, session, host)
	if !ok {
		return nil
	}
	return &found
}

func (m *Mover) awaiting(name string) *Awaiting {
	awaited := Awaiting{Session: name}
	started, running := m.needs.Turns.TurnStartedAt(name)
	last, measured := m.needs.Turns.LastTurn(name)
	if !running || !measured {
		return &awaited
	}
	if remaining := last - m.needs.Now().Sub(started); remaining > 0 {
		awaited.Remaining, awaited.Estimated = remaining, true
	}
	return &awaited
}
