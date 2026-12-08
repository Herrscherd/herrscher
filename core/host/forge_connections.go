package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
)

const issueTriggerSession = "issue-trigger"

func (h *connectorHost) forgeService() (connectors.Service, bool) {
	if h == nil {
		return connectors.Service{}, false
	}
	verbs, ok := h.families[forgeport.KindGitHub]
	if !ok || verbs == nil {
		return connectors.Service{}, false
	}
	return verbs.service, true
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
		return forgeport.Open(ctx, forgeport.KindGitHub, target.Repo.Host(), creds)
	}
}

type forgeCloner struct {
	forges *connectorHost
}

func (c forgeCloner) Clone(ctx context.Context, spec, workspace string) (string, error) {
	service, ok := c.forges.forgeService()
	if !ok {
		return "", contracts.ErrForgeNotConnected
	}
	repo, err := contracts.ParseRepoRef(forgeport.GitHubHost + "/" + spec)
	if err != nil {
		return "", err
	}
	creds, err := service.ForgeCredentials(ctx, connectors.Caller{}, repo, contracts.EffectRead)
	if err != nil {
		return "", err
	}
	return forge.New(creds).Clone(ctx, spec, workspace)
}
