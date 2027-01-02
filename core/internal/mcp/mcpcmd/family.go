// Package mcpcmd declares the mcp commands: it reads their arguments, asks the registry of the MCP servers, and renders what
// it answers.
package mcpcmd

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcalls"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
)

// FamilyName is the word every mcp command starts with.
const FamilyName = "mcp"

const (
	verbAdd       = "add"
	verbConnect   = "connect"
	verbDiscover  = "discover"
	verbDisable   = "disable"
	verbEnable    = "enable"
	verbHeader    = "header"
	verbImport    = "import"
	verbList      = "list"
	verbLoading   = "loading"
	verbProviders = "providers"
	verbRemove    = "remove"
	verbRestart   = "restart"
	verbRule      = "rule"
	verbWeight    = "weight"
)

const (
	paramName      = "name"
	paramCommand   = "command"
	paramArgs      = "args"
	paramURL       = "url"
	paramTransport = "transport"
	paramEnv       = "env"
	paramAgent     = "agent"
	paramSession   = "session"
	paramDefault   = "default"
	paramRenew     = "renew"
	paramFrom      = "from"
	paramTrust     = "trust-tracked"
	paramTool      = "tool"
	paramRule      = "rule"
	paramMode      = "mode"
	paramDeep      = "deep"
	paramRole      = "role"
)

const renewRequested = "true"

// Needs is everything the mcp commands are built from. Lang is the language of the operator, ChangeLimit bounds a change of the servers in use, and Links receives the address a sign in opens.
type Needs struct {
	Registry    *mcpregistry.Registry
	Messages    *clitext.Messages
	Lang        func() i18n.Language
	ChangeLimit time.Duration
	Links       io.Writer
	Home        func() (string, error)
	Engines     func() []declaration.MCPEngine
	Providers   func(ctx context.Context, relOf func(kind string) (string, bool)) []ProviderLook
	Calls       func(since, now time.Time) ([]mcpcalls.Call, []string, error)
	Visible     func(ctx context.Context, agent string) bool
	Clock       func() time.Time
}

type commands struct {
	Needs
}

// Family returns the mcp commands built from needs.
func Family(needs Needs) (command.FamilyNode, error) {
	verbs := commands{Needs: needs}
	var failures []error
	node := command.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleOperator,
		verbs.add(cli.TreeName(verbAdd, &failures)),
		verbs.connect(cli.TreeName(verbConnect, &failures)),
		verbs.discover(cli.TreeName(verbDiscover, &failures)),
		verbs.use(cli.TreeName(verbDisable, &failures), needs.Registry.Disable, disabledText),
		verbs.use(cli.TreeName(verbEnable, &failures), needs.Registry.Enable, enabledText),
		verbs.header(cli.TreeName(verbHeader, &failures)),
		verbs.importFile(cli.TreeName(verbImport, &failures)),
		verbs.list(cli.TreeName(verbList, &failures)),
		verbs.loading(cli.TreeName(verbLoading, &failures)),
		verbs.providers(cli.TreeName(verbProviders, &failures)),
		verbs.remove(cli.TreeName(verbRemove, &failures)),
		verbs.restart(cli.TreeName(verbRestart, &failures)),
		verbs.rule(cli.TreeName(verbRule, &failures)),
		verbs.weight(cli.TreeName(verbWeight, &failures)),
	).Daemon(command.DaemonIfRunning)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

// ConnectArgs is the command that signs in to the server.
func ConnectArgs(server string) []string {
	return []string{FamilyName, verbConnect, server}
}

// HeaderArgs is the command that asks for the headers of the server for the session, renewing its access token first with renew.
func HeaderArgs(session, server string, renew bool) []string {
	args := append([]string{FamilyName, verbHeader}, cli.FlagArg(paramSession, session)...)
	args = append(args, cli.FlagArg(paramName, server)...)
	if renew {
		args = append(args, cli.FlagArg(paramRenew, renewRequested)...)
	}
	return args
}

// LoadingNames lists the words of the loadings an MCP server can carry.
func LoadingNames() []string {
	loadings := mcp.Loadings()
	names := make([]string, 0, len(loadings))
	for _, loading := range loadings {
		names = append(names, string(loading))
	}
	return names
}

// ToolRuleNames lists the words of the rules a tool can carry.
func ToolRuleNames() []string {
	rules := mcp.ToolRules()
	names := make([]string, 0, len(rules))
	for _, rule := range rules {
		names = append(names, string(rule))
	}
	return names
}

func (c commands) add(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		declared, err := c.declarationOf(input)
		if err != nil {
			return contracts.Result{}, err
		}
		return c.reply(c.phrase(clitext.MCPAdded, clitext.Params{clitext.ParamName: declared.Name}), c.Registry.Add(ctx, declared))
	})).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramCommand, clitext.CmdParamMCPCommand, false).CommandLine().
		ValueParam(paramArgs, clitext.CmdParamMCPArgs, false).CommandLine().
		ValueParam(paramURL, clitext.CmdParamMCPURL, false).CredentialURL().
		ValueParam(paramTransport, clitext.CmdParamMCPTransport, false).
		ValueParam(paramEnv, clitext.CmdParamMCPEnv, false).Secret()
}

func (c commands) connect(name command.Name) command.LeafNode {
	return command.Leaf(name, contracts.EffectWrite, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		restarted, err := c.Registry.Connect(ctx, serverOf(input), c.prompt())
		return c.replyStarted(restarted, err)
	}).Bound(c.startLimit()).Access(contracts.Resource(FamilyName)).
		ValueParam(paramName, clitext.CmdParamMCPName, false)
}

func (c commands) use(
	name command.Name,
	change func(ctx context.Context, server string, target mcpregistry.Target) error,
	done func(text *clitext.Translator, server string, target mcpregistry.Target) string,
) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		server, target := serverOf(input), targetOf(input)
		return c.reply(done(c.text(), server, target), change(ctx, server, target))
	})).Bound(c.ChangeLimit).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramAgent, clitext.CmdParamMCPAgent, false).
		ValueParam(paramSession, clitext.CmdParamMCPSession, false).
		Param(paramDefault, clitext.CmdParamMCPDefault, false)
}

func (c commands) header(name command.Name) command.LeafNode {
	return outsideSessions(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		renew := trimmed(input, paramRenew) == renewRequested
		headers, err := c.Registry.SessionHeaders(ctx, trimmed(input, paramSession), trimmed(input, paramName), renew)
		if err != nil {
			return contracts.Result{}, c.explain(err)
		}
		payload, err := json.Marshal(headers)
		return contracts.DataResult(string(payload)), err
	})).
		ValueParam(paramSession, clitext.CmdParamMCPHeaderSession, true).
		SessionParam(paramSession).
		ValueParam(paramName, clitext.CmdParamMCPName, true).
		ValueParam(paramRenew, clitext.CmdParamMCPHeaderRenew, false)
}

func (c commands) importFile(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		from := input.Get(paramFrom)
		count, err := c.Registry.Import(ctx, from, input.Bool(paramTrust))
		return c.reply(c.phrase(clitext.MCPImported, clitext.Params{clitext.ParamCount: count, clitext.ParamFrom: from}), err)
	})).
		ValueParam(paramFrom, clitext.CmdParamMCPFrom, true).
		Param(paramTrust, clitext.CmdParamMCPTrust, false)
}

func (c commands) list(name command.Name) command.LeafNode {
	return command.Leaf(name, contracts.EffectRead, func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		listing := c.Registry.Listing()
		text, report := c.text(), c.callsOf(ctx, listing)
		return cli.Rendered(cli.Rows(entriesOf(listing, report)), func(*clitext.Messages, i18n.Language) (string, error) {
			return listingText(text, listing, report), nil
		}), nil
	})
}

func (c commands) remove(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		server := serverOf(input)
		return c.reply(c.phrase(clitext.MCPRemoved, clitext.Params{clitext.ParamName: server}), c.Registry.Remove(ctx, server))
	})).
		ValueParam(paramName, clitext.CmdParamMCPName, false)
}

func (c commands) restart(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		bounded, cancel := context.WithTimeout(ctx, c.startLimit())
		defer cancel()
		restarted, err := c.Registry.Restart(bounded, serverOf(input))
		return c.replyStarted(restarted, err)
	})).Bound(c.startLimit()).
		ValueParam(paramName, clitext.CmdParamMCPName, false)
}

func (c commands) rule(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(_ context.Context, input command.Input) (contracts.Result, error) {
		tool := trimmed(input, paramTool)
		server, err := c.Registry.SetToolRule(serverOf(input), tool, trimmed(input, paramRule))
		return c.reply(toolRuleText(c.text(), server, tool), err)
	})).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramTool, clitext.CmdParamMCPTool, false).
		ValueParam(paramRule, clitext.CmdParamMCPRule, false)
}

func (c commands) loading(name command.Name) command.LeafNode {
	return ownerDecides(command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		mode := trimmed(input, paramMode)
		server, err := c.Registry.SetLoading(ctx, serverOf(input), mode)
		return c.reply(c.loadingText(server, mode), err)
	})).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramMode, clitext.CmdParamMCPMode, false)
}

func (c commands) weight(name command.Name) command.LeafNode {
	return command.Leaf(name, contracts.EffectAdmin, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		agent, text := input.Get(paramAgent), c.text()
		weighing, err := c.Registry.Weigh(ctx, agent, input.Get(paramRole), input.Bool(paramDeep))
		if err != nil {
			return contracts.Result{}, c.explain(err)
		}
		return cli.Rendered(weighing.Results, func(*clitext.Messages, i18n.Language) (string, error) {
			return weighingText(text, agent, weighing), nil
		}), nil
	}).Daemon(command.DaemonRequired).Reconciled(false).Access(contracts.Resource(FamilyName)).
		ValueParam(paramAgent, clitext.CmdParamToolWeightAgent, true).
		Param(paramDeep, clitext.CmdParamToolWeightDeep, false).
		ValueParam(paramRole, clitext.CmdParamToolWeightRole, false)
}

func outsideSessions(leaf command.LeafNode) command.LeafNode {
	return leaf.Sessions(command.SessionNever).Stewards(command.SessionNever).Access(contracts.Resource(FamilyName))
}

func ownerDecides(leaf command.LeafNode) command.LeafNode {
	return outsideSessions(leaf.HumanDecides(cli.AlwaysHuman)).Role(contracts.RoleOwner)
}

func (c commands) startLimit() time.Duration {
	return mcpregistry.SignInWait + c.ChangeLimit
}

func (c commands) text() *clitext.Translator {
	return c.Messages.For(c.Lang())
}

func (c commands) phrase(key clitext.Key, params clitext.Params) string {
	return c.text().Text(key, params)
}

func (c commands) explain(err error) error {
	return Explain(c.Messages, i18n.Resolve(c.Lang()), err)
}

func (c commands) reply(text string, err error) (contracts.Result, error) {
	if err != nil {
		return contracts.Result{}, c.explain(err)
	}
	return contracts.DataResult(text), nil
}

func serverOf(input command.Input) string {
	return cli.FirstOperand(input.Get(paramName), input.Rest)
}

func targetOf(input command.Input) mcpregistry.Target {
	return mcpregistry.Target{Agent: trimmed(input, paramAgent), Session: trimmed(input, paramSession), Default: input.Bool(paramDefault)}
}

func trimmed(input command.Input, param string) string {
	return strings.TrimSpace(input.Get(param))
}
