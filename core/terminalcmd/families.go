package terminalcmd

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func setupCheckLeaf(runs Runs, failures *[]error) contracts.LeafNode {
	return childLeaf(runs, setupCheckVerb(), contracts.EffectRead, failures).
		Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll).
		Param(ProbeParam, clitext.ManageFlagSetupProbe, false)
}

func setupScreenLeaf(runs Runs, failures *[]error) contracts.LeafNode {
	return childLeaf(runs, setupScreenVerb(), contracts.EffectRead, failures).
		Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll)
}

func setupRunLeaf(runs Runs, failures *[]error) contracts.LeafNode {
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
	return leaf.Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
}

func setupFamilyNode(runs Runs) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(familySetup, &failures), contracts.RoleOperator,
		setupCheckLeaf(runs, &failures),
		setupScreenLeaf(runs, &failures),
		setupRunLeaf(runs, &failures),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func pluginFamilyNode(runs Runs) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(familyPlugin, &failures), contracts.RoleOperator,
		childLeaf(runs, pluginListVerb(), contracts.EffectRead, &failures).
			ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
			Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll),
		withPluginParams(childLeaf(runs, pluginAddVerb(), contracts.EffectAdmin, &failures)).Access(pluginResource),
		withPluginParams(childLeaf(runs, pluginRemoveVerb(), contracts.EffectAdmin, &failures)).Access(pluginResource),
		withPluginPinParams(leafOf(runs, []string{familyPlugin, verbPin}, contracts.EffectAdmin, &failures)).Access(pluginResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever),
		withPluginPinParams(leafOf(runs, []string{familyPlugin, verbUnpin}, contracts.EffectAdmin, &failures)).Access(pluginResource).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func withPluginParams(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.
		ValueParam(ModuleParam, clitext.CmdParamPluginModule, false).
		Param(NoBuildParam, clitext.CmdParamPluginNoBuild, false).
		ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
		Param(YesParam, clitext.ManageFlagYes, false)
}

func withPluginPinParams(leaf contracts.LeafNode) contracts.LeafNode {
	return leaf.
		ValueParam(ModuleParam, clitext.CmdParamPluginModule, false).
		ValueParam(HostFlagParam, clitext.ManageFlagHost, false).
		Param(YesParam, clitext.ManageFlagYes, false)
}

func connectFamilyNode(runs Runs) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(familyConnect, &failures), contracts.RoleOperator,
		childLeaf(runs, connectStatusVerb(), contracts.EffectRead, &failures).
			Role(contracts.RoleViewer).Sessions(contracts.SessionAll).Stewards(contracts.SessionAll),
		leafOf(runs, []string{familyConnect, verbLogin}, contracts.EffectWrite, &failures).Bound(interactiveBound).
			ValueParam(ConnectHostParam, clitext.CmdParamConnectHost, false).
			ValueParam(ConnectFoldersParam, clitext.CmdParamConnectFolders, false),
		leafOf(runs, []string{familyConnect, verbLogout}, contracts.EffectWrite, &failures).
			ValueParam(ConnectHostParam, clitext.CmdParamConnectHost, false),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func proxyFamilyNode(runs Runs) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(familyProxy, &failures), contracts.RoleOperator,
		leafOf(runs, []string{familyProxy, verbCommand}, contracts.EffectAdmin, &failures).Bound(interactiveBound),
		leafOf(runs, []string{familyProxy, verbEvents}, contracts.EffectRead, &failures).Bound(interactiveBound),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func accountFamilyNode(runs Runs) (contracts.FamilyNode, error) {
	var failures []error
	node := contracts.Family(
		cli.TreeName(FamilyAccount, &failures), contracts.RoleOperator,
		leafOf(runs, []string{FamilyAccount, VerbList}, contracts.EffectAdmin, &failures),
		leafOf(runs, []string{FamilyAccount, VerbAdd}, contracts.EffectAdmin, &failures).Bound(interactiveBound).
			ValueParam(AccountHostParam, clitext.CmdParamAccountAddHost, false),
		leafOf(runs, []string{FamilyAccount, VerbRemove}, contracts.EffectAdmin, &failures).Bound(interactiveBound),
		leafOf(runs, []string{FamilyAccount, VerbDefault}, contracts.EffectAdmin, &failures),
		leafOf(runs, []string{FamilyAccount, VerbLabel}, contracts.EffectWrite, &failures),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
