package host

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbPropose            = "propose"
	proposeVerbPrefix      = verbPropose + "-"
	verbProposals          = "proposals"
	verbKeep               = "keep"
	verbIgnore             = "ignore"
	paramConnectorProposal = "proposal"
)

var errConnectorProposalName = localized.NewSentinel(clitext.HostFaultConnectorProposalName, "name a proposal (see the proposals verb of its family)")

func (v *connectorVerbs) proposable() bool {
	return slices.ContainsFunc(v.connector().Operations(), func(spec contracts.OperationSpec) bool { return spec.Proposable })
}

func (v *connectorVerbs) proposedOperation(path []string) (contracts.OperationSpec, bool) {
	if len(path) != familyVerbWords || !strings.HasPrefix(path[1], proposeVerbPrefix) {
		return contracts.OperationSpec{}, false
	}
	spec, ok := v.connector().Operation(strings.TrimPrefix(path[1], proposeVerbPrefix))
	return spec, ok && spec.Proposable
}

func (v *connectorVerbs) propose(ctx context.Context, spec contracts.OperationSpec, input contracts.Input) (contracts.Result, error) {
	request, err := v.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(request.Local) > 0 {
		return contracts.Result{}, errConnectorLocalForbidden
	}
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	item, err := v.service.Propose(ctx, caller, request)
	if err != nil {
		return contracts.Result{}, v.localizedFailure(ctx, err)
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorProposed, clitext.Params{clitext.ParamID: item.ID, clitext.ParamInstance: request.Target})), nil
}

func (v *connectorVerbs) keep(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	identifier, err := v.proposalID(input)
	if err != nil {
		return contracts.Result{}, err
	}
	var result contracts.Result
	err = v.service.Decide(identifier, func(spec contracts.OperationSpec, request connectors.Request) error {
		caller, callerErr := v.caller(ctx)
		if callerErr != nil {
			return callerErr
		}
		var runErr error
		result, runErr = v.execute(ctx, spec, request, caller)
		return runErr
	})
	if err != nil {
		return contracts.Result{}, err
	}
	return result, nil
}

func (v *connectorVerbs) ignore(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	identifier, err := v.proposalID(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := v.service.Ignore(identifier); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorIgnored, clitext.Params{clitext.ParamID: identifier})), nil
}

func (v *connectorVerbs) proposalID(input contracts.Input) (string, error) {
	rest := input.Rest
	identifier, flagged := input.Lookup(paramConnectorProposal)
	if !flagged && len(rest) > 0 {
		identifier, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return "", errConnectorMixedForms
	}
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return "", errConnectorProposalName
	}
	return identifier, nil
}

func (v *connectorVerbs) listProposals(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	items, err := v.service.Proposals()
	if err != nil {
		return contracts.Result{}, err
	}
	lang := v.language(ctx)
	return cli.Rendered(items, func(*clitext.Messages, i18n.Language) (string, error) {
		return v.proposalsText(lang, items), nil
	}), nil
}

func (v *connectorVerbs) proposalsText(lang i18n.Language, items []connectors.Proposal) string {
	if len(items) == 0 {
		return v.textIn(lang, clitext.HostConnectorNoProposals, clitext.Params{clitext.ParamFamily: v.family})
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
