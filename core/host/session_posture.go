package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type postureNoteError struct {
	note string
}

func (e *postureNoteError) Error() string { return e.note }

func postureSetter(store *state.State, hook func(ctx context.Context, name string) string) func(ctx context.Context, session, mode string) error {
	return func(ctx context.Context, session, mode string) error {
		if _, err := manager.CheckSessionMode(store, GateFor, session, mode); err != nil {
			return err
		}
		if err := store.SetSessionApprovals(session, mode); err != nil {
			return err
		}
		if note := hook(ctx, session); note != "" {
			return &postureNoteError{note: note}
		}
		return nil
	}
}
