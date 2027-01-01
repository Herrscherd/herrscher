package sessionstore

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const movedRestartGrace = 5 * time.Second

// Restarter restarts the bridge of a session, and gives it grace to stop.
type Restarter interface {
	RestartWithin(sess supervisor.Session, grace time.Duration) error
}

// Moving gives the sessions of Store as they move between hosts. Claim takes the turn of an idle session, and PartDir holds the transcripts Courier hands over.
type Moving struct {
	Store     *state.State
	Restarter Restarter
	PartDir   string
	Claim     func(session string) (func(), bool)
	Courier   lifecycle.Courier
}

// Find returns the session named name.
func (m Moving) Find(name string) (relocation.Session, error) {
	sess, err := m.recorded(name)
	if err != nil {
		return relocation.Session{}, err
	}
	return relocation.Session{
		Name:        sess.Name,
		Host:        sess.Host,
		Project:     sess.Project,
		Repo:        sess.RepoName(),
		Worktree:    sess.Worktree,
		RunDir:      sess.Dir,
		Backend:     sess.Vendor,
		Account:     sess.Account,
		ResumeToken: sess.ResumeToken,
	}, nil
}

func (m Moving) recorded(name string) (state.Session, error) {
	sess, found := m.Store.FindSession(name)
	if !found {
		return state.Session{}, &roster.NotFoundError{Name: name}
	}
	return sess, nil
}

// Settle records that the session name lives in place.
func (m Moving) Settle(name string, place relocation.Place) error {
	return m.Store.SetMovedSession(name, place.Host, place.Worktree, place.ResumeToken)
}

// Restart starts the session name again where it is recorded.
func (m Moving) Restart(name string) error {
	sess, err := m.recorded(name)
	if err != nil {
		return err
	}
	return m.Restarter.RestartWithin(Supervised(sess), movedRestartGrace)
}

// ClaimIdle takes the turn of the session name when it is idle, given back by what it returns.
func (m Moving) ClaimIdle(name string) (func(), bool) {
	return m.Claim(name)
}

// HandOver gives the session name the last of its own transcript, and reports whether it was delivered.
func (m Moving) HandOver(ctx context.Context, name string) bool {
	return m.Courier.Carry(ctx, name, transcripts.Last(m.Store.Log(), transcripts.Path(m.PartDir, name), lifecycle.HandoffDepth), contracts.HandoffFull)
}

// CheckWriter refuses a caller who may not write in the project of session.
func (m Moving) CheckWriter(ctx context.Context, session string) error {
	actor, err := m.Store.ActorOfPrincipal(authz.PrincipalFrom(ctx).ID)
	if err != nil {
		return err
	}
	return projects.RoleFault(m.Store.RequireSessionProjectRole(session, actor, projects.RoleWrite))
}
