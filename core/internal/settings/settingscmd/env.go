package settingscmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envfile"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	familyEnv   = "env"
	verbRequest = "request"
	paramReason = "reason"
	hiddenValue = "(set, hidden)"
	envResource = contracts.Resource(familyEnv)
)

var errRequestOutside = localized.NewSentinel(clitext.HostFaultEnvRequestOutside, "env request is how a session asks the operator for a secret; from a terminal, run `herrscher env set`")

func (c commands) envFamily(name func(string) command.Name) command.FamilyNode {
	return command.Family(
		name(familyEnv), contracts.RoleOperator,
		command.Leaf(name(verbGet), contracts.EffectRead, c.envGet).Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll).
			ValueParam(paramKey, clitext.CmdParamEnvKey, false),
		command.Leaf(name(verbRequest), contracts.EffectSend, c.envRequest).Role(contracts.RoleMember).Sessions(command.SessionAll).Announced(false).Access(envResource).
			Param(paramKey, clitext.CmdParamEnvKey, true).
			ValueParam(paramReason, clitext.CmdParamEnvReason, false),
		command.Leaf(name(verbSet), contracts.EffectAdmin, c.envSet).Stewards(command.SessionAsks).Access(envResource).
			Param(paramKey, clitext.CmdParamEnvKey, true).
			Param(paramValue, clitext.CmdParamEnvValue, true).Secret(),
		command.Leaf(name(verbUnset), contracts.EffectAdmin, c.envUnset).Stewards(command.SessionAsks).Access(envResource).
			Param(paramKey, clitext.CmdParamEnvKey, true),
	)
}

func (c commands) envGet(ctx context.Context, input command.Input) (contracts.Result, error) {
	key := strings.TrimSpace(cli.FirstOperand(input.Get(paramKey), input.Rest))
	if key == "" {
		return variableLines(c.Variables.All(ctx))
	}
	return variableLines(c.Variables.Named(ctx, key))
}

func (c commands) envRequest(ctx context.Context, input command.Input) (contracts.Result, error) {
	key := strings.TrimSpace(input.Get(paramKey))
	if err := envfile.CheckKey(key); err != nil {
		return contracts.Result{}, err
	}
	session := authz.PrincipalFrom(ctx).Session
	if session == "" {
		return contracts.Result{}, errRequestOutside
	}
	if err := c.AskOperator(session, key, strings.TrimSpace(input.Get(paramReason))); err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(c.Messages.Text(c.Language(), clitext.HostEnvRequested, clitext.Params{clitext.ParamKey: key}))
}

func (c commands) envSet(ctx context.Context, input command.Input) (contracts.Result, error) {
	key := strings.TrimSpace(input.Get(paramKey))
	if err := checkCaller(ctx, key); err != nil {
		return contracts.Result{}, err
	}
	kept, err := c.Variables.Set(ctx, key, input.Get(paramValue))
	if err != nil {
		return contracts.Result{}, c.Vault(c.Language()).Failure(err)
	}
	return cli.Data(c.keptIn(kept, clitext.HostConfigSet, clitext.HostEnvVaultSet))
}

func (c commands) envUnset(ctx context.Context, input command.Input) (contracts.Result, error) {
	key := strings.TrimSpace(input.Get(paramKey))
	if err := checkCaller(ctx, key); err != nil {
		return contracts.Result{}, err
	}
	kept, err := c.Variables.Unset(ctx, key)
	if err != nil {
		return contracts.Result{}, c.Vault(c.Language()).Failure(err)
	}
	return cli.Data(c.keptIn(kept, clitext.HostConfigUnset, clitext.HostEnvVaultUnset))
}

func checkCaller(ctx context.Context, key string) error {
	if authz.PrincipalFrom(ctx).Session == "" {
		return nil
	}
	return settings.CheckSessionWrites(key)
}

func variableLines(variables []settings.Variable, err error) (contracts.Result, error) {
	if err != nil {
		return contracts.Result{}, err
	}
	lines := make([]string, 0, len(variables))
	for _, variable := range variables {
		value := variable.Value
		if variable.Hidden {
			value = hiddenValue
		}
		lines = append(lines, variable.Key+"="+value)
	}
	return contracts.DataResult(strings.Join(lines, "\n")), nil
}
