package relocation

import (
	"context"
	"errors"
)

func (m *Mover) settle(ctx context.Context, session Session, destination Place) error {
	if err := m.needs.Sessions.Settle(session.Name, destination); err != nil {
		return err
	}
	startErr := m.startThere(ctx, session.Name, destination)
	if startErr == nil {
		return nil
	}
	if err := m.needs.Sessions.Settle(session.Name, session.place()); err != nil {
		return &LeftAtDestinationError{Cause: errors.Join(startErr, err)}
	}
	return errors.Join(startErr, m.needs.Sessions.Restart(session.Name))
}

func (m *Mover) startThere(ctx context.Context, name string, destination Place) error {
	if err := m.needs.Sessions.Restart(name); err != nil {
		return err
	}
	if destination.ResumeToken == "" && !m.needs.Sessions.HandOver(ctx, name) {
		return ErrHandOverRefused
	}
	return nil
}
