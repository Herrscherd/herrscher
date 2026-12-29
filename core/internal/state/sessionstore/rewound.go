package sessionstore

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Rewound gives the sessions of Store as they are brought back to a checkpoint.
type Rewound struct {
	Store *state.State
}

// Find returns the session named name.
func (r Rewound) Find(name string) (rewind.Session, error) {
	recorded, found := r.Store.FindSession(name)
	if !found {
		return rewind.Session{}, &roster.NotFoundError{Name: name}
	}
	return RewoundOf(recorded), nil
}

// RewoundOf returns recorded as it is brought back to a checkpoint.
func RewoundOf(recorded state.Session) rewind.Session {
	return rewind.Session{
		Name:        recorded.Name,
		Key:         recorded.Incarnation,
		Worktree:    recorded.Worktree,
		Scratch:     recorded.Scratch,
		Remote:      recorded.Host != "",
		Dir:         launchcmd.Folder(recorded.Dir, recorded.Worktree),
		Vendor:      recorded.Vendor,
		Model:       recorded.ModelID,
		Command:     recorded.Cmd,
		ResumeToken: recorded.ResumeToken,
	}
}

// Launcher opens, closes and restarts the sessions of the running daemon.
type Launcher interface {
	CreateCoordinated(ctx context.Context, spec gateway.CreateSession, vendor, model string) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
	RestartWithResume(name, token string) error
}

// Rewinder forks and resumes the sessions of Store through Launcher.
type Rewinder struct {
	Store    *state.State
	Launcher Launcher
}

// Fork opens the session name as source is recorded, from the commit base.
func (r Rewinder) Fork(ctx context.Context, source, name, base string) error {
	origin, found := r.Store.FindSession(source)
	if !found {
		return &roster.NotFoundError{Name: source}
	}
	_, err := r.Launcher.CreateCoordinated(ctx, gateway.CreateSession{
		Name:         name,
		Project:      origin.Project,
		Cmd:          origin.Cmd,
		Backend:      origin.Backend,
		Agent:        origin.Agent,
		Base:         base,
		TerminalOnly: true,
	}, origin.Vendor, "")
	return err
}

// Discard closes the session name with the work it holds.
func (r Rewinder) Discard(ctx context.Context, name string) error {
	_, err := r.Launcher.Close(ctx, name, true)
	return err
}

// Resume restarts the session name on the conversation token.
func (r Rewinder) Resume(name, token string) error {
	return r.Launcher.RestartWithResume(name, token)
}
