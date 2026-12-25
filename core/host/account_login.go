package host

import (
	"context"
	"errors"
	"io"
	"os/exec"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// AccountLoginOn returns the command, not started yet, that connects the account name of vendor on the host called hostName, on the terminal of the person who runs it. The vendor CLI of that host does the login and keeps it there.
func AccountLoginOn(ctx context.Context, layout RuntimeLayout, messages *clitext.Messages, hostName, vendor string, name contracts.ProfileName) (*exec.Cmd, error) {
	persisted, err := state.ReadState(DefaultStatePath())
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.SessionRead, nil)
	}
	dialer := hostDialer(messages, clitext.ClientLanguage, io.Discard, layout, runner.NewSSHVersion())
	host, transport, err := newPlacement(persisted, dialer, func() string { return sourceVersionOf(ctx, persisted) }).Reach(hostName)
	if missing, found := errors.AsType[*fleet.NotProvisionedError](err); found {
		return nil, messages.Failure(clitext.ClientLanguage(), missing, clitext.HostCheckNoProvision, clitext.Params{clitext.ParamHost: missing.Name})
	}
	if err != nil {
		return nil, err
	}
	return transport.Terminal(ctx, host.Bin, nsAccount, verbAdd, vendor, string(name)), nil
}
