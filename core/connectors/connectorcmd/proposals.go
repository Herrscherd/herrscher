package connectorcmd

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

func (c *Commands) proposable() bool {
	return slices.ContainsFunc(c.connector().Operations(), func(spec connector.OperationSpec) bool { return spec.Proposable })
}

func (c *Commands) proposedOperation(path []string) (connector.OperationSpec, bool) {
	if len(path) != commandWords || !strings.HasPrefix(path[1], proposePrefix) {
		return connector.OperationSpec{}, false
	}
	spec, ok := c.connector().Operation(strings.TrimPrefix(path[1], proposePrefix))
	return spec, ok && spec.Proposable
}

func (c *Commands) propose(ctx context.Context, spec connector.OperationSpec, input command.Input) (contracts.Result, error) {
	request, err := c.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(request.Local) > 0 {
		return contracts.Result{}, errLocalForbidden
	}
	caller, err := c.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	item, err := c.needs.Service.Propose(ctx, caller, request)
	if err != nil {
		return contracts.Result{}, c.localizedFailure(ctx, err)
	}
	return contracts.DataResult(c.text(ctx, clitext.HostConnectorProposed, clitext.Params{clitext.ParamID: item.ID, clitext.ParamInstance: request.Target})), nil
}

func (c *Commands) keep(ctx context.Context, input command.Input) (contracts.Result, error) {
	identifier, err := c.proposalID(input)
	if err != nil {
		return contracts.Result{}, err
	}
	var result contracts.Result
	err = c.needs.Service.Decide(identifier, func(spec connector.OperationSpec, request connectors.Request) error {
		caller, callerErr := c.caller(ctx)
		if callerErr != nil {
			return callerErr
		}
		var runErr error
		result, runErr = c.execute(ctx, spec, request, caller)
		return runErr
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return result, nil
}

func (c *Commands) ignore(ctx context.Context, input command.Input) (contracts.Result, error) {
	identifier, err := c.proposalID(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.needs.Service.Ignore(identifier); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(ctx, clitext.HostConnectorIgnored, clitext.Params{clitext.ParamID: identifier})), nil
}

func (c *Commands) proposalID(input command.Input) (string, error) {
	rest := input.Rest
	identifier, flagged := input.Lookup(paramProposal)
	if !flagged && len(rest) > 0 {
		identifier, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return "", errMixedForms
	}
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return "", errProposalName
	}
	return identifier, nil
}

func (c *Commands) listProposals(ctx context.Context, _ command.Input) (contracts.Result, error) {
	items, err := c.needs.Service.Proposals()
	if err != nil {
		return contracts.Result{}, err
	}
	lang := c.language(ctx)
	return cli.Rendered(items, func(*clitext.Messages, i18n.Language) (string, error) {
		return c.proposalsText(lang, items), nil
	}), nil
}

func (c *Commands) proposalsText(lang i18n.Language, items []connectors.Proposal) string {
	if len(items) == 0 {
		return c.textIn(lang, clitext.HostConnectorNoProposals, clitext.Params{clitext.ParamFamily: c.family})
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, proposalLine(item))
	}
	return strings.Join(lines, "\n")
}

func proposalLine(item connectors.Proposal) string {
	who := item.Proposer
	if who == "" {
		who = "operator"
	}
	return fmt.Sprintf("%s  %s  %s  %s  %s", item.ID, terminalText(item.Operation), terminalText(who), terminalText(item.Target), proposalArgs(item))
}

func proposalArgs(item connectors.Proposal) string {
	pairs := make(map[string]string, len(item.Paths)+len(item.Values))
	maps.Copy(pairs, item.Paths)
	maps.Copy(pairs, item.Values)
	args := make([]string, 0, len(pairs))
	for _, name := range slices.Sorted(maps.Keys(pairs)) {
		args = append(args, terminalText(name)+"="+terminalText(pairs[name]))
	}
	return strings.Join(args, " ")
}

func terminalText(text string) string {
	return termpaint.Escape(text).String()
}
