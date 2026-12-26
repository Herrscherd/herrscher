package host

import (
	"context"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type sessionLauncher interface {
	CreateCoordinated(ctx context.Context, spec contracts.CreateSession, vendor, model string) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
	RestartWithResume(name, token string) error
}

type launcherKey struct{}

func withLauncher(ctx context.Context, launcher sessionLauncher) context.Context {
	return context.WithValue(ctx, launcherKey{}, launcher)
}

func launcherFrom(ctx context.Context) (sessionLauncher, bool) {
	launcher, ok := ctx.Value(launcherKey{}).(sessionLauncher)
	return launcher, ok && launcher != nil
}

type rewindDaemon struct {
	store    *state.State
	launcher sessionLauncher
}

func (d rewindDaemon) Fork(ctx context.Context, source, name, base string) error {
	origin, ok := d.store.FindSession(source)
	if !ok {
		return &NotFoundError{Kind: kindSession, Name: source}
	}
	_, err := d.launcher.CreateCoordinated(ctx, contracts.CreateSession{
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

func (d rewindDaemon) Discard(ctx context.Context, name string) error {
	_, err := d.launcher.Close(ctx, name, true)
	return err
}

func (d rewindDaemon) Resume(name, token string) error {
	return d.launcher.RestartWithResume(name, token)
}

func newRewindDesk(store *state.State, sessions *sessionTable, models *modelcatalog.Discovery) *rewind.Desk {
	return rewind.NewDesk(rewind.Needs{
		Messages: sessions.messages,
		Store:    &sessions.checkpoints,
		Find: func(name string) (rewind.Session, error) {
			sess, ok := store.FindSession(name)
			if !ok {
				return rewind.Session{}, &NotFoundError{Kind: kindSession, Name: name}
			}
			return rewoundSession(sess), nil
		},
		ClaimIdle: sessions.ClaimIdle,
		Conversations: func(session rewind.Session) (conversation.Store, error) {
			return conversationsOf(models, session)
		},
		Daemon: func(ctx context.Context) (rewind.Daemon, bool) {
			launcher, running := launcherFrom(ctx)
			return rewindDaemon{store: store, launcher: launcher}, running
		},
	})
}

func rewoundSession(sess state.Session) rewind.Session {
	return rewind.Session{
		Name:        sess.Name,
		Key:         sess.Incarnation,
		Worktree:    sess.Worktree,
		Scratch:     sess.Scratch,
		Remote:      sess.Host != "",
		Dir:         seedBackendDir(sess),
		Vendor:      sess.Vendor,
		Model:       sess.ModelID,
		Command:     sess.Cmd,
		ResumeToken: sess.ResumeToken,
	}
}

func conversationsOf(models *modelcatalog.Discovery, session rewind.Session) (conversation.Store, error) {
	kind := session.Vendor
	if kind == "" {
		launched, err := installedBackends(models).Kind(backends.Wish{Model: session.Model, Cmd: session.Command})
		if err != nil {
			return conversation.Store{}, err
		}
		kind = launched
	}
	home, err := os.UserHomeDir()
	return conversation.Store{Backend: kind, Home: home}, err
}

type checkpointTaker interface {
	Take(ctx context.Context, session rewind.Session, turn, text string) error
}

func (h *hub) takeCheckpoint(ctx context.Context, sess state.Session, turnID, text string) {
	session := rewoundSession(sess)
	if !session.Checkpointable() {
		return
	}
	end := h.persists.Begin()
	defer end()
	if err := h.checkpoints.Take(ctx, session, turnID, text); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), err, clitext.WarnSessionCheckpoint, map[string]any{clitext.ParamName: sess.Name})
	}
}
