package sessionstore

import (
	"context"
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

// Profiles reads the account profiles of this machine. Open returns their store, and Home the directory of the user who owns them.
type Profiles struct {
	Open func() (accounts.Store, error)
	Home func() (string, error)
}

// Of returns the profiles of vendor.
func (p Profiles) Of(vendor string) ([]account.Profile, error) {
	store, err := p.Open()
	if err != nil {
		return nil, err
	}
	stored, err := store.List()
	if err != nil {
		return nil, err
	}
	var profiles []account.Profile
	for _, profile := range stored {
		if profile.Vendor == vendor {
			profiles = append(profiles, account.Profile{Name: profile.Name, Default: profile.Default})
		}
	}
	return profiles, nil
}

// Check refuses a profile that vendor does not have here.
func (p Profiles) Check(vendor, profile string) error {
	store, err := p.Open()
	if err != nil {
		return err
	}
	_, _, err = store.Resolve(profile, vendor)
	return err
}

// Conversations returns where vendor keeps the conversations of profile.
func (p Profiles) Conversations(vendor, profile string) (conversation.Store, error) {
	store, err := p.Open()
	if err != nil {
		return conversation.Store{}, err
	}
	_, dir, err := store.Resolve(profile, vendor)
	if err != nil {
		return conversation.Store{}, err
	}
	home, err := p.Home()
	if err != nil {
		return conversation.Store{}, err
	}
	return conversation.Store{Backend: vendor, Home: home, Profile: dir}, nil
}

// Usable refuses, for another machine that asks, a profile that is absent here or that the CLI of vendor says is signed out.
func (p Profiles) Usable(ctx context.Context, run accounts.Runner, vendor, profile string) error {
	store, err := p.Open()
	if err != nil {
		return err
	}
	err = store.RequireSignedIn(ctx, run, vendor, profile)
	if errors.Is(err, accounts.ErrNotFound) || errors.Is(err, contracts.ErrProfileName) || errors.Is(err, accounts.ErrDisconnected) {
		return fmt.Errorf("%w: %w", sessionmove.ErrProfileUnavailable, err)
	}
	return err
}
