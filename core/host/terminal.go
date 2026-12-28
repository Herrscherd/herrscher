package host

import (
	"context"
	"maps"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/accounts/accountcmd"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

// NewTerminalRegistry builds the registry of the terminal families alone. It reads neither the configuration nor the state, so a host that cannot start can still be repaired by its setup.
func NewTerminalRegistry(messages *clitext.Messages, runs terminalcmd.Runs, lang i18n.Language) (*cli.Registry, error) {
	reg := newRegistry(messages)
	err := terminalcmd.Mount(reg, runs)
	if err == nil {
		err = terminalcmd.Complete(reg, runs)
	}
	if err != nil {
		return nil, errortext.Localize(messages, lang, err)
	}
	reg.Intercept(nil, func(_ contracts.Facts, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, errortext.Localize(messages, lang, err)
		}
	})
	return reg, nil
}

func daemonRuns(needs accountcmd.Needs) terminalcmd.Runs {
	runs := terminalcmd.DaemonRuns()
	maps.Copy(runs, accountRuns(needs))
	return runs
}
