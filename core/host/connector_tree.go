package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type connectorGate struct {
	role     contracts.Role
	sessions contracts.SessionAccess
	stewards contracts.SessionAccess
}

func gateOf(class authz.ConnectorClass) connectorGate {
	closed := connectorGate{contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever}
	switch class {
	case authz.ConnectorRead:
		return connectorGate{contracts.RoleViewer, contracts.SessionReads, contracts.SessionAll}
	case authz.ConnectorPropose, authz.ConnectorSend:
		return connectorGate{contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll}
	case authz.ConnectorAsk:
		return connectorGate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks}
	case authz.ConnectorOperatorOnly, authz.NotConnector:
		return closed
	}
	return closed
}

func effectClass(effect contracts.Effect) authz.ConnectorClass {
	switch effect {
	case contracts.EffectRead:
		return authz.ConnectorRead
	case contracts.EffectWrite:
		return authz.ConnectorAsk
	case contracts.EffectSend:
		return authz.ConnectorSend
	case contracts.EffectAdmin:
		return authz.ConnectorOperatorOnly
	}
	return authz.ConnectorOperatorOnly
}

func isToolClass(class authz.ConnectorClass) bool {
	return class == authz.ConnectorRead || class == authz.ConnectorPropose
}

type connectorTree struct {
	failures []error
	classes  map[string]authz.ConnectorClass
	hosted   map[string]bool
}

func newConnectorTree() *connectorTree {
	return &connectorTree{classes: make(map[string]authz.ConnectorClass), hosted: make(map[string]bool)}
}

func (t *connectorTree) name(text string) contracts.Name {
	return cli.TreeName(text, &t.failures)
}

func (t *connectorTree) leaf(verb string, effect contracts.Effect, class authz.ConnectorClass, help string, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	t.classes[verb] = class
	gate := gateOf(class)
	return contracts.Leaf(t.name(verb), effect, run).Help(help).
		Role(gate.role).Sessions(gate.sessions).Stewards(gate.stewards).Tool(isToolClass(class))
}

func hostLeaf(tree *connectorTree, verb string, effect contracts.Effect, class authz.ConnectorClass, help string, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	tree.hosted[verb] = true
	return tree.leaf(verb, effect, class, help, run)
}

func (v *connectorVerbs) node() (contracts.FamilyNode, error) {
	tree := newConnectorTree()
	leaves := []contracts.Command{
		hostLeaf(tree, verbList, contracts.EffectRead, authz.ConnectorRead, clitext.CmdHelpConnectorList, v.list),
		hostLeaf(tree, verbLog, contracts.EffectRead, authz.ConnectorRead, clitext.CmdHelpConnectorLog, v.log).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
			ValueParam(paramConnectorAgent, clitext.CmdParamConnectorAgent, false).
			ValueParam(paramSession, clitext.CmdParamConnectorSession, false).
			ValueParam(paramConnectorLimit, clitext.CmdParamConnectorLimit, false),
		hostLeaf(tree, verbGrant, contracts.EffectAdmin, authz.ConnectorOperatorOnly, clitext.CmdHelpConnectorGrant, v.grant).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
			Param(paramConnectorAgent, clitext.CmdParamConnectorAgent, true).
			Param(paramConnectorAccess, clitext.CmdParamConnectorAccess, true),
		hostLeaf(tree, verbRemove, contracts.EffectWrite, authz.ConnectorAsk, clitext.CmdHelpConnectorRemove, v.remove).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false),
		v.addLeaf(tree),
		hostLeaf(tree, verbUsage, contracts.EffectRead, authz.ConnectorOperatorOnly, clitext.CmdHelpConnectorUsage, v.usage),
		hostLeaf(tree, verbPrune, contracts.EffectAdmin, authz.ConnectorOperatorOnly, clitext.CmdHelpConnectorPrune, v.prune).
			ValueParam(paramSession, clitext.CmdParamConnectorPruneSession, false).
			Param(paramConnectorGone, clitext.CmdParamConnectorPruneGone, false),
	}
	for _, spec := range v.connector().Operations() {
		leaves = append(leaves, v.operationLeaf(tree, spec))
		if spec.Proposable {
			leaves = append(leaves, v.proposeLeaf(tree, spec))
		}
	}
	if v.proposable() {
		leaves = append(leaves, v.proposalLeaves(tree)...)
	}
	if len(tree.failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(tree.failures...)
	}
	v.classes = tree.classes
	v.hosted = tree.hosted
	return contracts.Family(tree.name(v.family), contracts.RoleOperator, leaves...), nil
}

func (v *connectorVerbs) operationLeaf(tree *connectorTree, spec contracts.OperationSpec) contracts.LeafNode {
	leaf := tree.leaf(spec.Name, spec.Effect, effectClass(spec.Effect), spec.Help, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return v.runOperation(ctx, spec, input)
	})
	if access := spec.Access(); access.Resource != "" {
		leaf = leaf.Access(access.Resource)
	}
	return withOperationParams(leaf, spec)
}

func withOperationParams(leaf contracts.LeafNode, spec contracts.OperationSpec) contracts.LeafNode {
	for _, param := range spec.Params {
		leaf = leaf.ValueParam(param.Name, param.Help, param.Required && (param.Role == contracts.ParamValue || param.Role == contracts.ParamLocalSource))
	}
	return leaf
}

func (v *connectorVerbs) proposeLeaf(tree *connectorTree, spec contracts.OperationSpec) contracts.LeafNode {
	leaf := tree.leaf(proposeVerbPrefix+spec.Name, contracts.EffectWrite, authz.ConnectorPropose, clitext.CmdHelpConnectorPropose, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return v.propose(ctx, spec, input)
	})
	return withOperationParams(leaf, spec)
}

func (v *connectorVerbs) proposalLeaves(tree *connectorTree) []contracts.Command {
	return []contracts.Command{
		hostLeaf(tree, verbProposals, contracts.EffectRead, authz.ConnectorOperatorOnly, clitext.CmdHelpConnectorProposals, v.listProposals),
		hostLeaf(tree, verbKeep, contracts.EffectAdmin, authz.ConnectorOperatorOnly, clitext.CmdHelpConnectorKeep, v.keep).ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false),
		hostLeaf(tree, verbIgnore, contracts.EffectAdmin, authz.ConnectorOperatorOnly, clitext.CmdHelpConnectorIgnore, v.ignore).ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false),
	}
}
