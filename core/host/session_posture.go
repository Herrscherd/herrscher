package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type postureNoteError struct {
	note string
}

func (e *postureNoteError) Error() string { return e.note }

func (e *postureNoteError) MessageKey() clitext.Key { return clitext.HostFaultPostureHook }

func (e *postureNoteError) MessageParams() clitext.Params { return nil }

func sessionTakingMode(store *state.State, name, mode string) (state.Session, error) {
	if err := approval.CheckMode(mode); err != nil {
		return state.Session{}, err
	}
	sess, found := store.FindSession(name)
	if !found {
		return state.Session{}, &roster.NotFoundError{Name: name}
	}
	return sess, nil
}

func postureSetter(store *state.State, gates approval.Gates, hook func(ctx context.Context, name string) string) func(ctx context.Context, session, mode string) error {
	return func(ctx context.Context, session, mode string) error {
		sess, err := sessionTakingMode(store, session, mode)
		if err != nil {
			return err
		}
		if err := gates.CheckWorker(session, sess.Vendor, mode); err != nil {
			return err
		}
		if err := store.SetSessionApprovals(session, mode); err != nil {
			return err
		}
		if gates.Ungated(sess.Vendor) != nil {
			return nil
		}
		if note := hook(ctx, session); note != "" {
			return &postureNoteError{note: note}
		}
		return nil
	}
}
