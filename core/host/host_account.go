package host

import (
	"context"
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

type hostAccountError struct {
	Vendor string
	Name   string
	Host   string
}

func (e *hostAccountError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *hostAccountError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostFaultHostAccount, clitext.Params{
		clitext.ParamVendor: shellquote.Word(e.Vendor),
		clitext.ParamName:   shellquote.Word(e.Name),
		clitext.ParamHost:   shellquote.Word(e.Host),
	})
}

func (e *hostAccountError) Unwrap() error { return errRemoteProfileAbsent }

func requireConnectedProfile(ctx context.Context, run accounts.Runner, messages *clitext.Messages, vendor, profile string) error {
	store, err := accountStore(messages, BackendRequest{})
	if err != nil {
		return err
	}
	name, dir, err := store.Resolve(profile, vendor)
	if errors.Is(err, accounts.ErrNotFound) || errors.Is(err, contracts.ErrProfileName) {
		return fmt.Errorf("%w: %w", sessionmove.ErrProfileUnavailable, err)
	}
	if err != nil || name == "" {
		return err
	}
	env, err := declaration.ProfileEnv(vendor, dir)
	if err != nil {
		return err
	}
	if accounts.StateOf(ctx, run, vendor, env) == accountlist.Disconnected {
		return fmt.Errorf("%w: %w", sessionmove.ErrProfileUnavailable, errAccountDisconnected)
	}
	return nil
}
