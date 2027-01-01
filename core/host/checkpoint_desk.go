package host

import (
	"context"
	"os"

	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func newRewindDesk(store *state.State, sessions *sessionTable, models *modelcatalog.Discovery, launcher sessionstore.Launcher) *rewind.Desk {
	return rewind.NewDesk(rewind.Needs{
		Messages:  sessions.messages,
		Store:     &sessions.checkpoints,
		Find:      sessionstore.Rewound{Store: store}.Find,
		ClaimIdle: sessions.ClaimIdle,
		Conversations: func(session rewind.Session) (conversation.Store, error) {
			return conversationsOf(models, session)
		},
		Daemon: func(context.Context) (rewind.Daemon, bool) {
			return sessionstore.Rewinder{Store: store, Launcher: launcher}, launcher != nil
		},
	})
}

func conversationsOf(models *modelcatalog.Discovery, session rewind.Session) (conversation.Store, error) {
	kind := session.Vendor
	if kind == "" {
		launched, err := agentlaunch.Installed(models).Kind(backends.Wish{Model: session.Model, Cmd: session.Command})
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

func (r *turnRecords) takeCheckpoint(ctx context.Context, sess state.Session, turnID, text string) {
	session := sessionstore.RewoundOf(sess)
	if !session.Checkpointable() {
		return
	}
	end := r.sessions.persists.Begin()
	defer end()
	if err := r.checkpoints.Take(ctx, session, turnID, text); err != nil {
		warnLiveCaused(r.messages, r.warnings, r.languages.session(sess.Name), err, clitext.WarnSessionCheckpoint, map[string]any{clitext.ParamName: sess.Name})
	}
}
