package connectorcmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type gate struct {
	role     contracts.Role
	sessions command.SessionAccess
	stewards command.SessionAccess
	tool     bool
}

func gateRead() gate {
	return gate{contracts.RoleViewer, command.SessionReads, command.SessionAll, true}
}

func gatePropose() gate {
	return gate{contracts.RoleOperator, command.SessionAll, command.SessionAll, true}
}

func gateSend() gate {
	return gate{contracts.RoleOperator, command.SessionAll, command.SessionAll, false}
}

func gateAsk() gate {
	return gate{contracts.RoleOperator, command.SessionAsks, command.SessionAsks, false}
}

func gateClosed() gate {
	return gate{contracts.RoleOperator, command.SessionNever, command.SessionNever, false}
}

func gateOfEffect(effect contracts.Effect) gate {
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

type treeBuilder struct {
	failures []error
	own      map[string]bool
}

func newTreeBuilder() *treeBuilder {
	return &treeBuilder{own: make(map[string]bool)}
}

func (t *treeBuilder) name(text string) command.Name {
	return cli.TreeName(text, &t.failures)
}

func (t *treeBuilder) leaf(verb string, effect contracts.Effect, access gate, help string, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
	return command.Leaf(t.name(verb), effect, run).Help(help).
		Role(access.role).Sessions(access.sessions).Stewards(access.stewards).Tool(access.tool)
}

func (t *treeBuilder) ownLeaf(verb string, effect contracts.Effect, access gate, run func(context.Context, command.Input) (contracts.Result, error)) command.LeafNode {
	t.own[verb] = true
	return t.leaf(verb, effect, access, string(clitext.ConnectorHelpKey(verb)), run)
}
