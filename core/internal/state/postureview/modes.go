package postureview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Modes gives a stored session its approval mode, when its backend can hold it.
type Modes struct {
	Store *state.State
	Gates approval.Gates
}

// SetSession saves the mode a person gives to a session.
func (m Modes) SetSession(session, mode string) error {
	sess, err := m.taking(session, mode)
	if err != nil {
		return err
	}
	if err := m.Gates.CheckSession(session, sess.Vendor, mode); err != nil {
		return err
	}
	return m.Store.SetSessionApprovals(session, mode)
}

// SetWorker saves the mode a lead gives to its worker, then asks hook to write it where a gated backend reads it. What hook could
// not write, it says.
func (m Modes) SetWorker(ctx context.Context, worker, mode string, hook func(ctx context.Context, session string) string) error {
	sess, err := m.taking(worker, mode)
	if err != nil {
		return err
	}
	if err := m.Gates.CheckWorker(worker, sess.Vendor, mode); err != nil {
		return err
	}
	if err := m.Store.SetSessionApprovals(worker, mode); err != nil {
		return err
	}
	if !m.Gates.Gated(sess.Vendor) {
		return nil
	}
	if note := hook(ctx, worker); note != "" {
		return &approval.HookError{Note: note}
	}
	return nil
}

func (m Modes) taking(name, mode string) (state.Session, error) {
	if err := approval.CheckMode(mode); err != nil {
		return state.Session{}, err
	}
	sess, found := m.Store.FindSession(name)
	if !found {
		return state.Session{}, &roster.NotFoundError{Name: name}
	}
	return sess, nil
}
