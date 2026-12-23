package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

const mcpResource = contracts.Resource(nsMCP)

func mountMCPFamily(reg *cli.Registry, registry mcpRegistry, weigh, header cli.Runner) error {
	node, err := mcpFamilyNode(registry, weigh, header)
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func mcpFamilyNode(registry mcpRegistry, weigh, header cli.Runner) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	sessionless := func(leaf contracts.LeafNode) contracts.LeafNode {
		return leaf.Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Access(mcpResource)
	}
	ownerOnly := func(leaf contracts.LeafNode) contracts.LeafNode {
		return sessionless(leaf).Role(contracts.RoleOwner)
	}
	node := contracts.Family(
		name(nsMCP), contracts.RoleOperator,
		ownerOnly(contracts.Leaf(name(verbMCPAdd), contracts.EffectAdmin, registry.addRun).HumanDecides(alwaysHuman)).
			ValueParam(paramName, clitext.CmdParamMCPName, false).
			ValueParam(paramMCPCmd, clitext.CmdParamMCPCommand, false).CommandLine().
			ValueParam(paramMCPArgs, clitext.CmdParamMCPArgs, false).CommandLine().
			ValueParam(paramMCPURL, clitext.CmdParamMCPURL, false).CredentialURL().
			ValueParam(paramMCPTrans, clitext.CmdParamMCPTransport, false).
			ValueParam(paramMCPEnv, clitext.CmdParamMCPEnv, false).Secret(),
		contracts.Leaf(name(verbMCPConnect), contracts.EffectWrite, registry.connectRun).Bound(mcpSignInWait+manager.MCPOperationTimeout).Access(mcpResource).
			ValueParam(paramName, clitext.CmdParamMCPName, false),
		ownerOnly(contracts.Leaf(name(verbMCPDisable), contracts.EffectAdmin, registry.toggleRun(true)).HumanDecides(alwaysHuman)).Bound(manager.MCPOperationTimeout).
			ValueParam(paramName, clitext.CmdParamMCPName, false).
			ValueParam(paramAgent, clitext.CmdParamMCPAgent, false).
			ValueParam(paramSession, clitext.CmdParamMCPSession, false).
			Param(paramMCPDefault, clitext.CmdParamMCPDefault, false),
		ownerOnly(contracts.Leaf(name(verbMCPEnable), contracts.EffectAdmin, registry.toggleRun(false)).HumanDecides(alwaysHuman)).Bound(manager.MCPOperationTimeout).
			ValueParam(paramName, clitext.CmdParamMCPName, false).
			ValueParam(paramAgent, clitext.CmdParamMCPAgent, false).
			ValueParam(paramSession, clitext.CmdParamMCPSession, false).
			Param(paramMCPDefault, clitext.CmdParamMCPDefault, false),
		sessionless(contracts.Leaf(name(verbMCPHeader), contracts.EffectAdmin, header)).
			ValueParam(paramSession, clitext.CmdParamMCPHeaderSession, true).
			SessionParam(paramSession).
			ValueParam(paramName, clitext.CmdParamMCPName, true).
			ValueParam(paramRenew, clitext.CmdParamMCPHeaderRenew, false),
		ownerOnly(contracts.Leaf(name(verbMCPImport), contracts.EffectAdmin, registry.importRun).HumanDecides(alwaysHuman)).
			ValueParam(paramMCPFrom, clitext.CmdParamMCPFrom, true).
			Param(paramMCPTrust, clitext.CmdParamMCPTrust, false),
		contracts.Leaf(name(verbMCPList), contracts.EffectRead, registry.listRun),
		ownerOnly(contracts.Leaf(name(verbMCPRemove), contracts.EffectAdmin, registry.removeRun).HumanDecides(alwaysHuman)).
			ValueParam(paramName, clitext.CmdParamMCPName, false),
		ownerOnly(contracts.Leaf(name(verbMCPRestart), contracts.EffectAdmin, registry.restartRun).HumanDecides(alwaysHuman)).Bound(mcpRestartLimit).
			ValueParam(paramName, clitext.CmdParamMCPName, false),
		ownerOnly(contracts.Leaf(name(verbMCPRule), contracts.EffectAdmin, registry.ruleRun).HumanDecides(alwaysHuman)).
			ValueParam(paramName, clitext.CmdParamMCPName, false).
			ValueParam(paramMCPTool, clitext.CmdParamMCPTool, false).
			ValueParam(paramMCPRule, clitext.CmdParamMCPRule, false),
		contracts.Leaf(name(verbWeight), contracts.EffectAdmin, weigh).Daemon(contracts.DaemonRequired).Reconciled(false).Access(mcpResource).
			ValueParam(paramAgent, clitext.CmdParamToolWeightAgent, true).
			Param(paramMCPDeep, clitext.CmdParamToolWeightDeep, false).
			ValueParam(paramMCPRole, clitext.CmdParamToolWeightRole, false),
	).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (r mcpRegistry) addRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(r.add(ctx, input))
}

func (r mcpRegistry) connectRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(r.connect(ctx, input))
}

func (r mcpRegistry) listRun(_ context.Context, _ contracts.Input) (contracts.Result, error) {
	listing := r.store.MCPListingSnapshot()
	text := r.text()
	return cli.Rendered(cli.Rows(mcpListEntries(listing)), func(*clitext.Messages, i18n.Language) (string, error) {
		return r.list(text, listing), nil
	}), nil
}

func (r mcpRegistry) removeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(r.remove(ctx, input))
}

func (r mcpRegistry) restartRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, mcpRestartLimit)
	defer cancel()
	return cli.Data(r.restart(ctx, input))
}

func (r mcpRegistry) importRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(r.importFile(ctx, input))
}

func (r mcpRegistry) toggleRun(disabled bool) cli.Runner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(r.toggle(ctx, input, disabled))
	}
}

func (r mcpRegistry) ruleRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(r.rule(ctx, input))
}
