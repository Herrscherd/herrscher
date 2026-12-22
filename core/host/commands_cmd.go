package host

import (
	"context"
	"encoding/json"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const commandsName = "commands"

func commandsNode(cliMessages *clitext.Messages, lang languageSource, reg *cli.Registry) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(commandsName)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		if input.JSON {
			specs, specsErr := reg.Specs(lang())
			if specsErr != nil {
				slog.Warn("command help texts not fully rendered", "err", specsErr)
			}
			raw, marshalErr := json.Marshal(specs)
			return contracts.DataResult(string(raw)), marshalErr
		}
		help, helpErr := reg.Help(lang())
		if helpErr == nil {
			return contracts.DataResult(help), nil
		}
		warning, renderErr := cliMessages.For(lang()).Render(clitext.CmdHelpCommandsWarning, nil)
		if renderErr != nil {
			return contracts.Result{}, renderErr
		}
		return contracts.DataResult(help + "\n" + warning + cliMessages.CauseDetail(lang(), helpErr)), nil
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads), nil
}
