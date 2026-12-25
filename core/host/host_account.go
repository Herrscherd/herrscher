package host

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
)

type hostAccountError struct {
	Vendor string
	Name   string
	Host   string
}

func (e *hostAccountError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the refusal in lang, with the command that connects the account on its host.
func (e *hostAccountError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostFaultHostAccount, clitext.Params{
		clitext.ParamVendor: e.Vendor,
		clitext.ParamName:   e.Name,
		clitext.ParamHost:   e.Host,
	})
}

func (e *hostAccountError) Unwrap() error { return errRemoteProfileAbsent }

func requireConnectedProfile(ctx context.Context, run accounts.Runner, messages *clitext.Messages, vendor, profile string) error {
	store, err := accountStore(messages, BackendRequest{})
	if err != nil {
		return err
	}
	name, dir, err := store.Resolve(profile, vendor)
	if err != nil || name == "" {
		return err
	}
	env, err := declaration.ProfileEnv(vendor, dir)
	if err != nil {
		return err
	}
	if accounts.StateOf(ctx, run, vendor, env) == accountlist.Disconnected {
		return errAccountDisconnected
	}
	return nil
}
