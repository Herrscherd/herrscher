package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type connectorGate struct {
	role     contracts.Role
	sessions contracts.SessionAccess
	stewards contracts.SessionAccess
	tool     bool
}

func gateRead() connectorGate {
	return connectorGate{contracts.RoleViewer, contracts.SessionReads, contracts.SessionAll, true}
}

func gatePropose() connectorGate {
	return connectorGate{contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll, true}
}

func gateSend() connectorGate {
	return connectorGate{contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll, false}
}

func gateAsk() connectorGate {
	return connectorGate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks, false}
}

func gateClosed() connectorGate {
	return connectorGate{contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever, false}
}

func gateOfEffect(effect contracts.Effect) connectorGate {
	switch effect {
	case contracts.EffectRead:
		return gateRead()
	case contracts.EffectWrite:
		return gateAsk()
	case contracts.EffectSend:
		return gateSend()
	case contracts.EffectAdmin:
		return gateClosed()
	}
	return gateClosed()
}

type connectorTree struct {
	failures []error
	hosted   map[string]bool
}

func newConnectorTree() *connectorTree {
	return &connectorTree{hosted: make(map[string]bool)}
}

func (t *connectorTree) name(text string) contracts.Name {
	return cli.TreeName(text, &t.failures)
}

func (t *connectorTree) leaf(verb string, effect contracts.Effect, gate connectorGate, help string, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return contracts.Leaf(t.name(verb), effect, run).Help(help).
		Role(gate.role).Sessions(gate.sessions).Stewards(gate.stewards).Tool(gate.tool)
}

func hostLeaf(tree *connectorTree, verb string, effect contracts.Effect, gate connectorGate, help string, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	tree.hosted[verb] = true
	return tree.leaf(verb, effect, gate, help, run)
}

func (v *connectorVerbs) node() (contracts.FamilyNode, error) {
	tree := newConnectorTree()
	leaves := []contracts.Command{
		hostLeaf(tree, verbList, contracts.EffectRead, gateRead(), clitext.CmdHelpConnectorList, v.list),
		hostLeaf(tree, verbLog, contracts.EffectRead, gateRead(), clitext.CmdHelpConnectorLog, v.log).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
			ValueParam(paramConnectorAgent, clitext.CmdParamConnectorAgent, false).
			ValueParam(paramSession, clitext.CmdParamConnectorSession, false).
			ValueParam(paramConnectorLimit, clitext.CmdParamConnectorLimit, false),
		hostLeaf(tree, verbGrant, contracts.EffectAdmin, gateClosed(), clitext.CmdHelpConnectorGrant, v.grant).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
			Param(paramConnectorAgent, clitext.CmdParamConnectorAgent, true).
			Param(paramConnectorAccess, clitext.CmdParamConnectorAccess, true),
		hostLeaf(tree, verbRemove, contracts.EffectWrite, gateAsk(), clitext.CmdHelpConnectorRemove, v.remove).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false),
		v.addLeaf(tree),
		hostLeaf(tree, verbUsage, contracts.EffectRead, gateClosed(), clitext.CmdHelpConnectorUsage, v.usage),
		hostLeaf(tree, verbPrune, contracts.EffectAdmin, gateClosed(), clitext.CmdHelpConnectorPrune, v.prune).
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
	v.hosted = tree.hosted
	return contracts.Family(tree.name(v.family), contracts.RoleOperator, leaves...), nil
}

func (v *connectorVerbs) operationLeaf(tree *connectorTree, spec contracts.OperationSpec) contracts.LeafNode {
	leaf := tree.leaf(spec.Name, spec.Effect, gateOfEffect(spec.Effect), spec.Help, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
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
	leaf := tree.leaf(proposeVerbPrefix+spec.Name, contracts.EffectWrite, gatePropose(), clitext.CmdHelpConnectorPropose, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return v.propose(ctx, spec, input)
	})
	return withOperationParams(leaf, spec)
}

func (v *connectorVerbs) proposalLeaves(tree *connectorTree) []contracts.Command {
	return []contracts.Command{
		hostLeaf(tree, verbProposals, contracts.EffectRead, gateClosed(), clitext.CmdHelpConnectorProposals, v.listProposals),
		hostLeaf(tree, verbKeep, contracts.EffectAdmin, gateClosed(), clitext.CmdHelpConnectorKeep, v.keep).ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false),
		hostLeaf(tree, verbIgnore, contracts.EffectAdmin, gateClosed(), clitext.CmdHelpConnectorIgnore, v.ignore).ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false),
	}
}
