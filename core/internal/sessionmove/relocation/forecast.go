package relocation

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

// Forecast tells what a move would do if it were asked now. Refusal is why it may not run, and AfterTurn says it would wait
// for the end of the turn in progress. Uncommitted and ApprovalPending are read only for a caller who may act on the
// session; Uncommitted is nil when it could not be read, or when the session runs on another machine.
type Forecast struct {
	Refusal         error
	AfterTurn       bool
	Uncommitted     *sessionmove.Uncommitted
	ApprovalPending bool
}

// Check goes through the refusals of Move without moving anything.
func (m *Mover) Check(ctx context.Context, request Request) Forecast {
	session, err := m.writable(ctx, request.Session)
	if err != nil {
		return Forecast{Refusal: err}
	}
	forecast := m.foresee(ctx, session, request)
	forecast.Uncommitted = m.uncommitted(ctx, session)
	forecast.ApprovalPending = m.needs.ApprovalPending(session.Name)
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
