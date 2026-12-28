package operatorterminal

import (
	"context"
	"errors"
	"os/exec"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/statedir"
)

// LoginOn returns the command, not started yet, that connects the account name of vendor on the host called hostName, on the terminal of the person who runs it. The vendor CLI of that host does the login and keeps it there.
func LoginOn(ctx context.Context, layout runtimedir.Layout, messages *clitext.Messages, hostName, vendor string, name contracts.ProfileName) (*exec.Cmd, error) {
	persisted, err := state.ReadState(statedir.DefaultStatePath())
	if err != nil {
		return nil, messages.CausedFailure(clitext.ClientLanguage(), err, clitext.SessionRead, nil)
	}
	dialer := fleet.Dialer{Layout: layout, SSHVersion: runner.NewSSHVersion(), Unshared: func(string, error) {}}
	host, transport, err := hostview.NewPlacement(persisted, dialer, func() string { return hostview.SourceVersion(ctx, persisted) }).Reach(hostName)
	if missing, found := errors.AsType[*fleet.NotProvisionedError](err); found {
		return nil, messages.Failure(clitext.ClientLanguage(), missing, clitext.HostCheckNoProvision, clitext.Params{clitext.ParamHost: missing.Name})
	}
	if err != nil {
		return nil, err
	}
	return transport.Terminal(ctx, host.Bin, terminalcmd.FamilyAccount, terminalcmd.VerbAdd, vendor, string(name)), nil
}
