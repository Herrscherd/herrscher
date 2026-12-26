package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const issueTriggerSession = "issue-trigger"

func (h *connectorHost) forgeService() (connectors.Service, bool) {
	if h == nil {
		return connectors.Service{}, false
	}
	family, ok := h.families[forgeport.Family()]
	if !ok || family == nil {
		return connectors.Service{}, false
	}
	return family.service, true
}

func (h *connectorHost) forgeConnections(ctx context.Context) ([]connectors.ForgeConnection, error) {
	service, ok := h.forgeService()
	if !ok {
		return nil, nil
	}
	return service.ForgeConnections(ctx)
}

func issueTriggerOpener(forges *connectorHost) issuetrigger.Opener {
	return func(ctx context.Context, target issuetrigger.Target) (contracts.Forge, error) {
		service, ok := forges.forgeService()
		if !ok {
			return nil, contracts.ErrForgeNotConnected
		}
		caller := connectors.Caller{Session: issueTriggerSession, Incarnation: issueTriggerSession, Agent: target.Agent}
		creds, err := service.ForgeCredentials(ctx, caller, target.Repo, contracts.EffectRead)
		if err != nil {
			return nil, err
		}
		return forgeport.Open(ctx, forgeport.Family(), target.Repo.Host(), creds)
	}
}

type forgeCloner struct {
	forges func() *connectorHost
	store  *state.State
	clone  func(context.Context, contracts.ForgeCredentials, string, string) (string, error)
}

func (c forgeCloner) ForgeName() string { return forgeport.Name() }

func (c forgeCloner) Clone(ctx context.Context, spec, workspace string) (string, error) {
	service, ok := c.forges().forgeService()
	if !ok {
		return "", contracts.ErrForgeNotConnected
	}
	forgeHost, err := service.DefaultHost()
	if err != nil {
		return "", err
	}
	repo, err := contracts.ParseRepoRef(forgeHost.String() + "/" + spec)
	if err != nil {
		return "", err
	}
	caller, err := connectorCallerOf(c.store, authz.PrincipalFrom(ctx))
	if err != nil {
		return "", err
	}
	creds, err := service.ForgeCredentials(ctx, caller, repo, contracts.EffectRead)
	if err != nil {
		return "", err
	}
	directory, err := c.cloneWith(ctx, creds, forgeHost, spec, workspace)
	if errors.Is(err, forge.ErrRepoSpec) {
		return "", workplace.ErrRepositorySpec
	}
	return directory, err
}

func (c forgeCloner) cloneWith(ctx context.Context, creds contracts.ForgeCredentials, forgeHost contracts.ForgeHost, spec, workspace string) (string, error) {
	if c.clone != nil {
		return c.clone(ctx, creds, spec, workspace)
	}
	return forge.New(creds, forgeHost).Clone(ctx, spec, workspace)
}
