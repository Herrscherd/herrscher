package settingscmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
)

const (
	familyConfig    = "config"
	approvalsPrefix = "approvals."
	configResource  = contracts.Resource(familyConfig)
)

func (c commands) configFamily(name func(string) contracts.Name) contracts.FamilyNode {
	return contracts.Family(
		name(familyConfig), contracts.RoleOperator,
		contracts.Leaf(name(verbGet), contracts.EffectRead, c.configGet).Core(true).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			ValueParam(paramKey, clitext.CmdParamConfigGetKey, false),
		contracts.Leaf(name(verbSet), contracts.EffectAdmin, c.configSet).HumanDecides(changesApprovals).Stewards(contracts.SessionAsks).Access(configResource).
			Param(paramKey, clitext.CmdParamConfigSetKey, true).
			Param(paramValue, clitext.CmdParamConfigSetValue, true).Secret(),
		contracts.Leaf(name(verbUnset), contracts.EffectAdmin, c.configUnset).Stewards(contracts.SessionAsks).Access(configResource).
			Param(paramKey, clitext.CmdParamConfigUnsetKey, true),
	)
}

func changesApprovals(args []string) bool {
	return cli.HasPrefixWord(args, approvalsPrefix)
}

func (c commands) configGet(_ context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(c.Config.Get(cli.FirstOperand(input.Get(paramKey), input.Rest)))
}

func (c commands) configSet(_ context.Context, input contracts.Input) (contracts.Result, error) {
	edited, err := c.Config.Set(input.Get(paramKey), input.Get(paramValue))
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(c.configEdited(edited, clitext.HostConfigSet))
}

func (c commands) configUnset(_ context.Context, input contracts.Input) (contracts.Result, error) {
	edited, err := c.Config.Unset(input.Get(paramKey))
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(c.configEdited(edited, clitext.HostConfigUnset))
}

func (c commands) configEdited(edited settings.Edited, done clitext.Key) (string, error) {
	lang := c.Language()
	reply, err := c.Messages.Text(lang, done, clitext.Params{clitext.ParamKey: edited.Key, clitext.ParamPath: edited.Path})
	if err != nil || edited.Backup == "" {
		return reply, err
	}
	backup, err := c.Messages.Text(lang, clitext.HostConfigBackup, clitext.Params{clitext.ParamPath: edited.Backup})
	return reply + "\n" + backup, err
}
