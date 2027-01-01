package sessioncmd

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/shell"
)

const paramShellCommand = "cmd"

// ShellNeeds is what the command that runs a shell line in a session asks of its host. ApprovalWait is
// how long an approval may keep the line waiting before it runs.
type ShellNeeds struct {
	Messages     *clitext.Messages
	Language     func() i18n.Language
	Shell        *shell.Shell
	ApprovalWait time.Duration
}

// Shell returns the command that runs a shell line in the folder of a session.
func Shell(name func(verb string) command.Name, needs ShellNeeds) command.LeafNode {
	return command.Leaf(name("shell"), contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		outcome, err := needs.Shell.Run(ctx, input.Get(paramName), input.Get(paramShellCommand))
		return cli.Data(needs.shown(outcome), err)
	}).Bound(needs.ApprovalWait+shell.Timeout).Role(contracts.RoleOperator).Sessions(command.SessionAsks).Stewards(command.SessionAll).
		Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramShellCommand, clitext.CmdParamSessionShellCmd, true).CommandLine()
}

func (needs ShellNeeds) shown(outcome shell.Outcome) string {
	texts := needs.Messages.For(needs.Language())
	shown := outcome.Output
	if outcome.Truncated {
		shown += "\n" + texts.Text(clitext.SessionShellTruncated, nil)
	}
	if outcome.ExitCode != 0 {
		shown += "\n" + texts.Text(clitext.SessionShellExit, clitext.Params{clitext.ParamCode: outcome.ExitCode})
	}
	return shown
}
