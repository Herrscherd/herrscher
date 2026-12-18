package host

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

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
			raw, marshalErr := json.Marshal(commandSpecsJSON(specs))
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
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads).Stewards(contracts.SessionAll), nil
}

type paramJSON struct {
	Name          string `json:"Name"`
	Help          string `json:"Help"`
	Required      bool   `json:"Required"`
	ValueRequired bool   `json:"ValueRequired"`
}

type commandSpecJSON struct {
	Path         []string    `json:"path"`
	Help         string      `json:"help,omitempty"`
	Params       []paramJSON `json:"params,omitempty"`
	Tool         bool        `json:"tool,omitempty"`
	BoundSeconds int64       `json:"bound_seconds"`
}

func commandSpecsJSON(specs []cli.Spec) []commandSpecJSON {
	out := make([]commandSpecJSON, 0, len(specs))
	for _, spec := range specs {
		params := make([]paramJSON, 0, len(spec.Params))
		for _, p := range spec.Params {
			params = append(params, paramJSON{Name: p.Name, Help: p.Help, Required: p.Required, ValueRequired: p.ValueRequired})
		}
		out = append(out, commandSpecJSON{Path: spec.Path, Help: spec.Help, Params: params, Tool: spec.Tool, BoundSeconds: int64(spec.Bound / time.Second)})
	}
	return out
}
