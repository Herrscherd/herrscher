package host

import (
	"context"
	"errors"
	"io"
	"os/exec"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/statedir"
)

// AccountLoginOn returns the command, not started yet, that connects the account name of vendor on the host called hostName, on the terminal of the person who runs it. The vendor CLI of that host does the login and keeps it there.
func AccountLoginOn(ctx context.Context, layout RuntimeLayout, messages *clitext.Messages, hostName, vendor string, name contracts.ProfileName) (*exec.Cmd, error) {
	persisted, err := state.ReadState(statedir.DefaultStatePath())
	if err != nil {
		return nil, messages.CausedFailure(clitext.ClientLanguage(), err, clitext.SessionRead, nil)
	}
	dialer := hostDialer(messages, clitext.ClientLanguage, io.Discard, layout, runner.NewSSHVersion())
	host, transport, err := hostview.NewPlacement(persisted, dialer, func() string { return sourceVersionOf(ctx, persisted) }).Reach(hostName)
	if missing, found := errors.AsType[*fleet.NotProvisionedError](err); found {
		return nil, messages.Failure(clitext.ClientLanguage(), missing, clitext.HostCheckNoProvision, clitext.Params{clitext.ParamHost: missing.Name})
	}
	if err != nil {
		return nil, err
	}
	return transport.Terminal(ctx, host.Bin, terminalcmd.FamilyAccount, terminalcmd.VerbAdd, vendor, string(name)), nil
}
