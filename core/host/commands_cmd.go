package host

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"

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
		language := lang()
		specs, specsErr := reg.Specs(language)
		if specsErr != nil {
			slog.Warn("command help texts not fully rendered", "err", specsErr)
		}
		text, err := commandsText(cliMessages, language, specs, specsErr)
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

func commandsText(cliMessages *clitext.Messages, lang i18n.Language, specs []contracts.Spec, specsErr error) (string, error) {
	usage := usageLines(specs)
	if specsErr == nil {
		return usage, nil
	}
	warning, renderErr := cliMessages.For(lang).Render(clitext.CommandsWarning, nil)
	if renderErr != nil {
		return "", renderErr
	}
	return usage + "\n" + warning + cliMessages.CauseDetail(lang, specsErr), nil
}

func usageLines(specs []contracts.Spec) string {
	lines := make([]string, 0, len(specs))
	for index := range specs {
		lines = append(lines, usageLine(&specs[index]))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func usageLine(spec *contracts.Spec) string {
	var line strings.Builder
	line.WriteString("  " + strings.Join(spec.Path, " "))
	for _, param := range spec.Params {
		line.WriteString(" " + paramUsage(param))
	}
	if spec.Help != "" {
		line.WriteString(": " + spec.Help)
	}
	return line.String()
}

func paramUsage(param contracts.SpecParam) string {
	switch {
	case param.Required:
		return "--" + param.Name + " <" + param.Name + ">"
	case param.Value:
		return "[--" + param.Name + " <" + param.Name + ">]"
	}
	return "[--" + param.Name + "]"
}
