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
	switch class {
	case authz.ConnectorRead:
		return connectorGate{contracts.RoleViewer, contracts.SessionReads, contracts.SessionAll}
	case authz.ConnectorPropose, authz.ConnectorSend:
		return connectorGate{contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll}
	case authz.ConnectorAsk:
		return connectorGate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks}
	case authz.ConnectorOperatorOnly, authz.NotConnector:
	}
	return connectorGate{contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever}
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
	}
	return authz.ConnectorOperatorOnly
}

func hostVerbEffect(verb string) contracts.Effect {
	switch verb {
	case verbList, verbLog:
		return contracts.EffectRead
	case verbAdd, verbRemove, verbPropose:
		return contracts.EffectWrite
	}
	return contracts.EffectAdmin
}

func hostVerbClass(verb string) authz.ConnectorClass {
	switch verb {
	case verbList, verbLog:
		return authz.ConnectorRead
	case verbAdd, verbRemove:
		return authz.ConnectorAsk
	case verbPropose:
		return authz.ConnectorPropose
	}
	return authz.ConnectorOperatorOnly
}

func connectorTool(effect contracts.Effect, proposal bool) bool {
	return effect == contracts.EffectRead || proposal
}

type connectorTree struct {
	failures []error
}

func (t *connectorTree) name(text string) contracts.Name {
	return cli.TreeName(text, &t.failures)
}

func (t *connectorTree) leaf(verb string, effect contracts.Effect, class authz.ConnectorClass, help string, proposal bool, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	gate := gateOf(class)
	return contracts.Leaf(t.name(verb), effect, run).Help(help).
		Role(gate.role).Sessions(gate.sessions).Stewards(gate.stewards).Tool(connectorTool(effect, proposal))
}

func (v *connectorVerbs) hostLeaf(tree *connectorTree, verb, help string, run func(context.Context, contracts.Input) (contracts.Result, error)) contracts.LeafNode {
	return tree.leaf(verb, hostVerbEffect(verb), hostVerbClass(verb), help, false, run)
}

func (v *connectorVerbs) node() (contracts.FamilyNode, error) {
	tree := &connectorTree{}
	leaves := []contracts.Command{
		v.hostLeaf(tree, verbList, clitext.CmdHelpConnectorList, v.list),
		v.hostLeaf(tree, verbLog, clitext.CmdHelpConnectorLog, v.log).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
			ValueParam(paramConnectorAgent, clitext.CmdParamConnectorAgent, false).
			ValueParam(paramSession, clitext.CmdParamConnectorSession, false).
			ValueParam(paramConnectorLimit, clitext.CmdParamConnectorLimit, false),
		v.hostLeaf(tree, verbGrant, clitext.CmdHelpConnectorGrant, v.grant).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false).
			Param(paramConnectorAgent, clitext.CmdParamConnectorAgent, true).
			Param(paramConnectorAccess, clitext.CmdParamConnectorAccess, true),
		v.hostLeaf(tree, verbRemove, clitext.CmdHelpConnectorRemove, v.remove).
			ValueParam(v.family, clitext.CmdParamConnectorInstance, false),
		v.addLeaf(tree),
		v.hostLeaf(tree, verbUsage, clitext.CmdHelpConnectorUsage, v.usage),
		v.hostLeaf(tree, verbPrune, clitext.CmdHelpConnectorPrune, v.prune).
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
	return contracts.Family(tree.name(v.family), contracts.RoleOperator, leaves...).Reconciled(false), nil
}

func (v *connectorVerbs) operationLeaf(tree *connectorTree, spec contracts.OperationSpec) contracts.LeafNode {
	leaf := tree.leaf(spec.Name, spec.Effect, effectClass(spec.Effect), spec.Help, false, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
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
	leaf := tree.leaf(proposeVerbPrefix+spec.Name, contracts.EffectWrite, authz.ConnectorPropose, clitext.CmdHelpConnectorPropose, true, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return v.propose(ctx, spec, input)
	})
	return withOperationParams(leaf, spec)
}

func (v *connectorVerbs) proposalLeaves(tree *connectorTree) []contracts.Command {
	return []contracts.Command{
		v.hostLeaf(tree, verbProposals, clitext.CmdHelpConnectorProposals, v.listProposals),
		v.hostLeaf(tree, verbKeep, clitext.CmdHelpConnectorKeep, v.keep).ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false),
		v.hostLeaf(tree, verbIgnore, clitext.CmdHelpConnectorIgnore, v.ignore).ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false),
	}
}
