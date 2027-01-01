package terminalcmd

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func setupCheckLeaf(runs Runs, failures *[]error) command.LeafNode {
	return childLeaf(runs, setupCheckVerb(), contracts.EffectRead, failures).
		Role(contracts.RoleViewer).Sessions(command.SessionAll).Stewards(command.SessionAll).
		Param(ProbeParam, clitext.ManageFlagSetupProbe, false)
}

func setupScreenLeaf(runs Runs, failures *[]error) command.LeafNode {
	return childLeaf(runs, setupScreenVerb(), contracts.EffectRead, failures).
		Role(contracts.RoleViewer).Sessions(command.SessionAll).Stewards(command.SessionAll)
}

func setupRunLeaf(runs Runs, failures *[]error) command.LeafNode {
	leaf := leafOf(runs, setupRunPath(), contracts.EffectAdmin, failures).Bound(interactiveBound).
		ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
		Param(NoBuildParam, clitext.ManageFlagSetupNoBuild, false).
		Param(NoTrialParam, clitext.ManageFlagSetupNoTrial, false).
		Param(ListParam, clitext.ManageFlagList, false).
		Param(YesParam, clitext.ManageFlagSetupYes, false).
		ValueParam(WithParam, clitext.ManageFlagWith, false)
	for _, category := range SetupCategoryNames() {
		leaf = leaf.ValueParam(category, clitext.CmdParamSetupCategory, false)
	}
	return leaf.Sessions(command.SessionNever).Stewards(command.SessionNever)
}

func setupFamilyNode(runs Runs) (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(familySetup, &failures), contracts.RoleOperator,
		setupCheckLeaf(runs, &failures),
		setupScreenLeaf(runs, &failures),
		setupRunLeaf(runs, &failures),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func pluginFamilyNode(runs Runs) (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(familyPlugin, &failures), contracts.RoleOperator,
		childLeaf(runs, pluginListVerb(), contracts.EffectRead, &failures).
			ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
			Role(contracts.RoleViewer).Sessions(command.SessionAll).Stewards(command.SessionAll),
		withPluginParams(childLeaf(runs, pluginAddVerb(), contracts.EffectAdmin, &failures)).Access(pluginResource),
		withPluginParams(childLeaf(runs, pluginRemoveVerb(), contracts.EffectAdmin, &failures)).Access(pluginResource),
		withPluginPinParams(leafOf(runs, []string{familyPlugin, verbPin}, contracts.EffectAdmin, &failures)).Access(pluginResource).Sessions(command.SessionNever).Stewards(command.SessionNever),
		withPluginPinParams(leafOf(runs, []string{familyPlugin, verbUnpin}, contracts.EffectAdmin, &failures)).Access(pluginResource).Sessions(command.SessionNever).Stewards(command.SessionNever),
	)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func withPluginParams(leaf command.LeafNode) command.LeafNode {
	return leaf.
		ValueParam(ModuleParam, clitext.CmdParamPluginModule, false).
		Param(NoBuildParam, clitext.CmdParamPluginNoBuild, false).
		ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
		Param(YesParam, clitext.ManageFlagYes, false)
}

func withPluginPinParams(leaf command.LeafNode) command.LeafNode {
	return leaf.
		ValueParam(ModuleParam, clitext.CmdParamPluginModule, false).
		ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
		Param(YesParam, clitext.ManageFlagYes, false)
}

func connectFamilyNode(runs Runs) (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(familyConnect, &failures), contracts.RoleOperator,
		childLeaf(runs, connectStatusVerb(), contracts.EffectRead, &failures).
			Role(contracts.RoleViewer).Sessions(command.SessionAll).Stewards(command.SessionAll),
		leafOf(runs, []string{familyConnect, verbLogin}, contracts.EffectWrite, &failures).Bound(interactiveBound).
			ValueParam(ConnectHostParam, clitext.CmdParamConnectHost, false).
			ValueParam(ConnectFoldersParam, clitext.CmdParamConnectFolders, false),
		leafOf(runs, []string{familyConnect, verbLogout}, contracts.EffectWrite, &failures).
			ValueParam(ConnectHostParam, clitext.CmdParamConnectHost, false),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func proxyFamilyNode(runs Runs) (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(familyProxy, &failures), contracts.RoleOperator,
		leafOf(runs, []string{familyProxy, verbCommand}, contracts.EffectAdmin, &failures).Bound(interactiveBound),
		leafOf(runs, []string{familyProxy, verbEvents}, contracts.EffectRead, &failures).Bound(interactiveBound),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func accountFamilyNode(runs Runs) (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(FamilyAccount, &failures), contracts.RoleOperator,
		leafOf(runs, []string{FamilyAccount, VerbList}, contracts.EffectAdmin, &failures),
		leafOf(runs, []string{FamilyAccount, VerbAdd}, contracts.EffectAdmin, &failures).Bound(interactiveBound).
			ValueParam(AccountHostParam, clitext.CmdParamAccountAddHost, false),
		leafOf(runs, []string{FamilyAccount, VerbRemove}, contracts.EffectAdmin, &failures).Bound(interactiveBound),
		leafOf(runs, []string{FamilyAccount, VerbDefault}, contracts.EffectAdmin, &failures),
		leafOf(runs, []string{FamilyAccount, VerbLabel}, contracts.EffectWrite, &failures),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
