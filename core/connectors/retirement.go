package connectors

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

// Remover takes an instance out of the catalogue and revokes what it holds.
type Remover interface {
	Remove(ctx context.Context, name string) (RevocationOutcome, error)
}

// Retirement removes an instance together with the reminders the operator still sees of it.
type Retirement struct {
	remover   Remover
	reminders *Reminders
	stuck     func(instance string)
}

// NewRetirement returns the retirement of the instances of remover. It calls stuck once for each reminder it could not withdraw.
func NewRetirement(remover Remover, reminders *Reminders, stuck func(instance string)) Retirement {
	return Retirement{remover: remover, reminders: reminders, stuck: stuck}
}

// Retire removes the instance name.
func (r Retirement) Retire(ctx context.Context, name string) (RevocationOutcome, error) {
	outcome, err := r.remover.Remove(ctx, name)
	if err != nil {
		return outcome, err
	}
	for range r.reminders.Forget(ctx, name) {
		r.stuck(name)
	}
	return outcome, nil
}

// NeedsReconnect reports whether err says the operator has to sign in again before the instance answers.
func NeedsReconnect(err error) bool {
	return errors.Is(err, oauthflow.ErrReconnect) || errors.Is(err, oauthflow.ErrUnnamedRefusal)
}
