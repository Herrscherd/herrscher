package connectorcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func (c *Commands) grant(ctx context.Context, input command.Input) (contracts.Result, error) {
	instance, err := c.instanceOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	access, err := connectors.ParseAccess(strings.TrimSpace(input.Get(paramAccess)))
	if err != nil {
		return contracts.Result{}, err
	}
	named := strings.TrimSpace(input.Get(paramAgent))
	if named == "" {
		return contracts.Result{}, errAgentMissing
	}
	if err := c.needs.Service.Catalog().Update(ctx, instance, func(held *connectors.Instance) error {
		*held = held.WithAccess(named, access)
		return nil
	}); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(ctx, clitext.HostConnectorGranted, clitext.Params{clitext.ParamInstance: instance, clitext.ParamAgent: named, clitext.ParamAccess: access.String()})), nil
}

func (c *Commands) prune(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := strings.TrimSpace(input.Get(paramSession))
	var removal connectors.Removal
	var err error
	switch {
	case input.Bool(paramGone) && session == "":
		removal, err = c.needs.Service.PruneGone(ctx)
	case session != "" && !input.Bool(paramGone):
		removal, err = c.needs.Service.PruneSession(ctx, session)
	default:
		return contracts.Result{}, errPruneTarget
	}
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(c.text(ctx, clitext.HostConnectorPruned, clitext.Params{clitext.ParamCount: removal.Files, clitext.ParamBytes: removal.Bytes})), nil
}

func (c *Commands) remove(ctx context.Context, input command.Input) (contracts.Result, error) {
	instance, err := c.instanceOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	outcome, err := c.needs.Retirement.Retire(ctx, instance)
	if err != nil {
		if outcome == connectors.RevocationNotConfirmed {
			text := c.text(ctx, clitext.HostFaultConnectorRevocationUnconfirmed, clitext.Params{clitext.ParamInstance: instance})
			return contracts.Result{}, cli.Phrase(text, err)
		}
		return contracts.Result{}, c.localizedFailure(ctx, err)
	}
	var key clitext.Key = clitext.HostConnectorRemoved
	if outcome == connectors.RevocationNotConfirmed {
		key = clitext.HostConnectorRemovedUnconfirmed
	}
	return contracts.DataResult(c.text(ctx, key, clitext.Params{clitext.ParamInstance: instance})), nil
}
