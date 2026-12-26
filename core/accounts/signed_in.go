package accounts

import (
	"context"
	"fmt"

	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrDisconnected reports a profile the vendor CLI says is signed out.
var ErrDisconnected = localized.NewSentinel(clitext.HostFaultAccountDisconnected, "the vendor CLI of this machine says the account is not connected")

// RequireSignedIn refuses a profile that is absent, or that the vendor CLI says is signed out. A CLI that does not answer refuses nothing.
func (s Store) RequireSignedIn(ctx context.Context, run Runner, vendor, profile string) error {
	name, dir, err := s.Resolve(profile, vendor)
	if err != nil || name == "" {
		return err
	}
	env, err := declaration.ProfileEnv(vendor, dir)
	if err != nil {
		return err
	}
	if StateOf(ctx, run, vendor, env) == accountlist.Disconnected {
		return fmt.Errorf("%s/%s: %w", vendor, name, ErrDisconnected)
	}
	return nil
}
