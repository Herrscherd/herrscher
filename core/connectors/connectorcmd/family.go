// Package connectorcmd declares the commands of a connector family: it reads their arguments, asks the service of the connector, and renders what it answers.
package connectorcmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const (
	verbList      = "list"
	verbLog       = "log"
	verbGrant     = "grant"
	verbRemove    = "remove"
	verbAdd       = "add"
	verbUsage     = "usage"
	verbPrune     = "prune"
	verbPropose   = "propose"
	verbProposals = "proposals"
	verbKeep      = "keep"
	verbIgnore    = "ignore"
	proposePrefix = verbPropose + "-"
	commandWords  = 2
)

const (
	paramName     = "name"
	paramSession  = "session"
	paramAgent    = "agent"
	paramAccess   = "access"
	paramLimit    = "limit"
	paramGone     = "gone"
	paramProposal = "proposal"
	paramJSON     = "json"
)

// Callers tells who runs a command. Caller names the session, or the operator, behind principal, and Incarnation the running life of a session, empty when none is held.
type Callers interface {
	Caller(principal authz.Principal) (connectors.Caller, error)
	Incarnation(session string) string
}

// Needs is everything the commands of one family are built from. Language is the language of the operator, and Reconnect tells the operator beside session to sign in to instance again.
type Needs struct {
	Service    connectors.Service
	Enrolment  *connectors.Enrolment
	Retirement connectors.Retirement
	Callers    Callers
	Reconnect  func(ctx context.Context, session string, instance connectors.Instance)
	Messages   *clitext.Messages
	Language   func() i18n.Language
}

// Commands are the commands of one connector family.
type Commands struct {
	needs  Needs
	family string
	own    map[string]bool
	node   contracts.FamilyNode
}

// New returns the commands of the connector of needs.Service. It fails on a connector whose words make no command.
func New(needs Needs) (*Commands, error) {
	commands := &Commands{needs: needs, family: needs.Service.Connector().Family()}
	node, err := commands.build()
	if err != nil {
		return nil, err
	}
	commands.node = node
	return commands, nil
}

// Node returns the family to mount in the command tree.
func (c *Commands) Node() contracts.FamilyNode { return c.node }

// Owns reports whether path names one of these commands.
func (c *Commands) Owns(path []string) bool {
	if _, operation := c.operationOf(path); operation {
		return true
	}
	_, own := c.ownVerb(path)
	return own
}

func (c *Commands) build() (contracts.FamilyNode, error) {
	tree := &treeBuilder{own: make(map[string]bool)}
	leaves := []contracts.Command{
		tree.ownLeaf(verbList, contracts.EffectRead, gateRead(), c.list),
		tree.ownLeaf(verbLog, contracts.EffectRead, gateRead(), c.log).
			ValueParam(c.family, clitext.CmdParamConnectorInstance, false).
			ValueParam(paramAgent, clitext.CmdParamConnectorAgent, false).
			ValueParam(paramSession, clitext.CmdParamConnectorSession, false).
			ValueParam(paramLimit, clitext.CmdParamConnectorLimit, false),
		tree.ownLeaf(verbGrant, contracts.EffectAdmin, gateClosed(), c.grant).
			ValueParam(c.family, clitext.CmdParamConnectorInstance, false).
			Param(paramAgent, clitext.CmdParamConnectorAgent, true).
			Param(paramAccess, clitext.CmdParamConnectorAccess, true),
		tree.ownLeaf(verbRemove, contracts.EffectWrite, gateAsk(), c.remove).
			ValueParam(c.family, clitext.CmdParamConnectorInstance, false),
		c.addLeaf(tree),
		tree.ownLeaf(verbUsage, contracts.EffectRead, gateClosed(), c.usage),
		tree.ownLeaf(verbPrune, contracts.EffectAdmin, gateClosed(), c.prune).
			ValueParam(paramSession, clitext.CmdParamConnectorPruneSession, false).
			Param(paramGone, clitext.CmdParamConnectorPruneGone, false),
	}
	for _, spec := range c.connector().Operations() {
		leaves = append(leaves, c.operationLeaf(tree, spec))
		if spec.Proposable {
			leaves = append(leaves, c.proposeLeaf(tree, spec))
		}
	}
	if c.proposable() {
		leaves = append(leaves, c.proposalLeaves(tree)...)
	}
	if len(tree.failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(tree.failures...)
	}
	c.own = tree.own
	return contracts.Family(tree.name(c.family), contracts.RoleOperator, leaves...), nil
}

func (c *Commands) operationLeaf(tree *treeBuilder, spec contracts.OperationSpec) contracts.LeafNode {
	leaf := tree.leaf(spec.Name, spec.Effect, gateOfEffect(spec.Effect), spec.Help, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return c.runOperation(ctx, spec, input)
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

func (c *Commands) proposeLeaf(tree *treeBuilder, spec contracts.OperationSpec) contracts.LeafNode {
	leaf := tree.leaf(proposePrefix+spec.Name, contracts.EffectWrite, gatePropose(), string(clitext.ConnectorHelpKey(verbPropose)), func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return c.propose(ctx, spec, input)
	})
	return withOperationParams(leaf, spec)
}

func (c *Commands) proposalLeaves(tree *treeBuilder) []contracts.Command {
	return []contracts.Command{
		tree.ownLeaf(verbProposals, contracts.EffectRead, gateClosed(), c.listProposals),
		tree.ownLeaf(verbKeep, contracts.EffectAdmin, gateClosed(), c.keep).ValueParam(paramProposal, clitext.CmdParamConnectorProposal, false),
		tree.ownLeaf(verbIgnore, contracts.EffectAdmin, gateClosed(), c.ignore).ValueParam(paramProposal, clitext.CmdParamConnectorProposal, false),
	}
}

func (c *Commands) ownVerb(path []string) (string, bool) {
	if len(path) != commandWords {
		return "", false
	}
	if c.own[path[1]] {
		return path[1], true
	}
	if _, proposed := c.proposedOperation(path); proposed {
		return verbPropose, true
	}
	return "", false
}

func (c *Commands) connector() *contracts.Connector { return c.needs.Service.Connector() }

func (c *Commands) language(ctx context.Context) i18n.Language {
	return clitext.CallerLanguage(ctx, c.needs.Language)
}

func (c *Commands) text(ctx context.Context, key clitext.Key, params clitext.Params) string {
	return c.textIn(c.language(ctx), key, params)
}

func (c *Commands) textIn(lang i18n.Language, key clitext.Key, params clitext.Params) string {
	return c.needs.Messages.For(lang).Text(key, params)
}

func (c *Commands) pluginText(lang i18n.Language) func(key string, params map[string]any) string {
	translator := c.needs.Messages.For(lang)
	return func(key string, params map[string]any) string {
		return translator.Text(clitext.ExternalKey(key), params)
	}
}
