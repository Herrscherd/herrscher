package accesscmd

import (
	"context"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type mappingTable map[string]string

func (c commands) addMapping(_ context.Context, input command.Input) (contracts.Result, error) {
	named := operandsOf(input, paramGroup)
	if err := c.Mappings.Add(named.holder, named.role); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostRoleMapAdded, clitext.Params{clitext.ParamGroup: named.holder, clitext.ParamRole: named.role})), nil
}

func (c commands) removeMapping(_ context.Context, input command.Input) (contracts.Result, error) {
	group := cli.FirstOperand(input.Get(paramGroup), input.Rest)
	if err := c.Mappings.Remove(group); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(clitext.HostRoleMapRemoved, clitext.Params{clitext.ParamGroup: group})), nil
}

func (c commands) listMappings(_ context.Context, _ command.Input) (contracts.Result, error) {
	return contracts.DataResult(mappingTable(c.Mappings.Table())), nil
}

func (t mappingTable) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(t) == 0 {
		return messages.For(lang).Text(clitext.HostRoleMapNone, nil), nil
	}
	var body strings.Builder
	for _, group := range slices.Sorted(maps.Keys(t)) {
		_, _ = body.WriteString("- " + group + "  " + t[group] + "\n")
	}
	return body.String(), nil
}
