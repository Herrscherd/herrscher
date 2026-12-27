package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type launcherKey struct{}

func withLauncher(ctx context.Context, launcher sessionstore.Launcher) context.Context {
	return context.WithValue(ctx, launcherKey{}, launcher)
}

func launcherFrom(ctx context.Context) (sessionstore.Launcher, bool) {
	launcher, ok := ctx.Value(launcherKey{}).(sessionstore.Launcher)
	return launcher, ok && launcher != nil
}

func newRewindDesk(store *state.State, sessions *sessionTable, models *modelcatalog.Discovery) *rewind.Desk {
	return rewind.NewDesk(rewind.Needs{
		Messages:  sessions.messages,
		Store:     &sessions.checkpoints,
		Find:      sessionstore.Rewound{Store: store}.Find,
		ClaimIdle: sessions.ClaimIdle,
		Conversations: func(session rewind.Session) (conversation.Store, error) {
			return conversationsOf(models, session)
		},
		Daemon: func(ctx context.Context) (rewind.Daemon, bool) {
			launcher, running := launcherFrom(ctx)
			return sessionstore.Rewinder{Store: store, Launcher: launcher}, running
		},
	})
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
	session := sessionstore.RewoundOf(sess)
	if !session.Checkpointable() {
		return
	}
	end := h.sessions.persists.Begin()
	defer end()
	if err := h.checkpoints.Take(ctx, session, turnID, text); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), err, clitext.WarnSessionCheckpoint, map[string]any{clitext.ParamName: sess.Name})
	}
}
