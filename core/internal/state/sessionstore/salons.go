package sessionstore

import (
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/following"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Salons reads and records which gateways follow each session of Store, and in which salon.
type Salons struct {
	Store *state.State
}

// Followed returns what follows the session named name.
func (s Salons) Followed(name string) (following.Session, error) {
	recorded, found := s.Store.FindSession(name)
	if !found {
		return following.Session{}, &roster.NotFoundError{Name: name}
	}
	return following.Session{
		Title:    s.Store.QualifiedName(name),
		Person:   recorded.Person,
		Gateways: recorded.BoundGateways(),
		Levels:   recorded.NotifyLevels,
		Opened:   recorded.OpenedSalons(),
	}, nil
}

// Bind records that a gateway follows the session named name.
func (s Salons) Bind(name string, binding following.Binding) error {
	found, err := s.bind(name, binding)
	if errors.Is(err, state.ErrSalonInUse) {
		return following.ErrSalonHeld
	}
	return foundOr(name, found, err)
}

func (s Salons) bind(name string, binding following.Binding) (bool, error) {
	if binding.Adopted {
		return s.Store.AdoptSessionGateway(name, binding.Gateway, binding.Level, binding.Salon)
	}
	openedAt := ""
	if !binding.OpenedAt.IsZero() {
		openedAt = binding.OpenedAt.UTC().Format(time.RFC3339)
	}
	return s.Store.FollowSessionGateway(name, binding.Gateway, binding.Level, binding.Salon, openedAt, binding.Transfer)
}

// Release records that a gateway no longer follows the session named name.
func (s Salons) Release(name, gateway string) (bool, error) {
	return s.Store.UnfollowSessionGateway(name, gateway)
}
