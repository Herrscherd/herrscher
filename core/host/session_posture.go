package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type postureNoteError struct {
	note string
}

func (e *postureNoteError) Error() string { return e.note }

func (e *postureNoteError) MessageKey() clitext.Key { return clitext.HostFaultPostureHook }

func (e *postureNoteError) MessageParams() clitext.Params { return nil }

func postureSetter(store *state.State, hook func(ctx context.Context, name string) string) func(ctx context.Context, session, mode string) error {
	return func(ctx context.Context, session, mode string) error {
		sess, err := manager.CheckSessionMode(store, GateFor, session, mode)
		if err != nil {
			return err
		}
		if err := manager.CheckWorkerMode(GateFor, session, sess.Vendor, mode); err != nil {
			return err
		}
		if err := store.SetSessionApprovals(session, mode); err != nil {
			return err
		}
		if !manager.VendorEnforces(GateFor, sess.Vendor) {
			return nil
		}
		if note := hook(ctx, session); note != "" {
			return &postureNoteError{note: note}
		}
		return nil
	}
}
