package host

import (
	"context"
	"encoding/json"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const commandsName = "commands"

func commandsNode(cliMessages *clitext.Messages, lang languageSource, reg *cli.Registry) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(commandsName)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(_ context.Context, _ contracts.Input) (contracts.Result, error) {
		specs, specsErr := reg.Specs(lang())
		if specsErr != nil {
			slog.Warn("command help texts not fully rendered", "err", specsErr)
		}
		text, err := commandsText(cliMessages, lang(), reg)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(commandCatalog{specs: specs, text: text}), nil
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads), nil
}

type commandCatalog struct {
	specs []contracts.Spec
	text  string
}

func (catalog commandCatalog) MarshalJSON() ([]byte, error) {
	return json.Marshal(catalog.specs)
}

func (catalog commandCatalog) RenderText(_ *clitext.Messages, _ i18n.Language) (string, error) {
	return catalog.text, nil
}

func commandsText(cliMessages *clitext.Messages, lang i18n.Language, reg *cli.Registry) (string, error) {
	help, helpErr := reg.Help(lang)
	if helpErr == nil {
		return help, nil
	}
	warning, renderErr := cliMessages.For(lang).Render(clitext.CmdHelpCommandsWarning, nil)
	if renderErr != nil {
		return "", renderErr
	}
	return help + "\n" + warning + cliMessages.CauseDetail(lang, helpErr), nil
}
