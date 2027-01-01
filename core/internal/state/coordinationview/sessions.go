// Package coordinationview gives the coordinator the stored sessions, agents, worktrees and postures it works on, in its own words.
package coordinationview

import (
	"context"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Recorded lists the stored sessions.
type Recorded interface {
	SnapshotSessions() []state.Session
}

// Lifecycle opens and closes the session of a worker.
type Lifecycle interface {
	CreateCoordinated(ctx context.Context, spec gateway.CreateSession, vendor, model string) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
}

// Sessions reads the recorded sessions, and opens and closes those of the workers. SetDone saves that a task is over.
type Sessions struct {
	Recorded  Recorded
	Lifecycle Lifecycle
	SetDone   func(name string, done bool) error
}

// MarkDone records that the task of a worker is over. A mark that is not saved is only logged: the report still leaves.
func (s Sessions) MarkDone(name string) {
	if err := s.SetDone(name, true); err != nil {
		slog.Warn("task done mark not saved", "session", name, "err", err)
	}
}

// All lists the recorded sessions. One that chose no language speaks French.
func (s Sessions) All() []coordination.Session {
	recorded := s.Recorded.SnapshotSessions()
	sessions := make([]coordination.Session, len(recorded))
	for idx := range recorded {
		sessions[idx] = coordination.Session{
			Name:        recorded[idx].Name,
			Incarnation: recorded[idx].Incarnation,
			Person:      personOf(recorded[idx]),
			Parent:      recorded[idx].Parent,
			Project:     recorded[idx].Project,
			Vendor:      recorded[idx].Vendor,
			Cmd:         recorded[idx].Cmd,
			Worktree:    recorded[idx].Worktree,
			Approvals:   recorded[idx].Approvals,
			Language:    recorded[idx].LanguageOr(i18n.French),
		}
	}
	return sessions
}

func personOf(sess state.Session) string {
	if sess.Guest {
		return ""
	}
	return sess.Person
}

// Create opens the session of a worker, as the local operator when nobody is named by the call.
func (s Sessions) Create(ctx context.Context, worker coordination.Worker) error {
	if contracts.PrincipalFrom(ctx) == "" {
		ctx = authz.WithPrincipal(ctx, authz.Principal{ID: authz.LocalPrincipal})
	}
	_, err := s.Lifecycle.CreateCoordinated(ctx, gateway.CreateSession{
		Name:    worker.Name,
		Project: worker.Project,
		Cmd:     worker.Cmd,
		Agent:   worker.Agent,
		Base:    worker.Base,
		Parent:  worker.Parent,
	}, worker.Vendor, worker.Model)
	return err
}

// Abandon closes the session of a worker, whatever it was doing.
func (s Sessions) Abandon(ctx context.Context, name string) error {
	_, err := s.Lifecycle.Close(ctx, name, true)
	return err
}
