package host

import (
	"context"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type repositoryGate interface {
	ForgeCredentials(ctx context.Context, caller connectors.Caller, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error)
}

type sessionOpener func(ctx context.Context, forgeHost contracts.ForgeHost, credentials contracts.ForgeCredentials) (contracts.Forge, error)

type closedRepositoryGate struct{}

func (closedRepositoryGate) ForgeCredentials(context.Context, connectors.Caller, contracts.ForgeRepoRef, contracts.Effect) (contracts.ForgeCredentials, error) {
	return nil, connectors.ErrRepositoryRefused
}

func forgeRepositoryGate(stateFile string, store *state.State) repositoryGate {
	plugins := contracts.Default.Connectors()
	for index := range plugins {
		if plugins[index].Connector.Family() == forgeport.KindGitHub {
			return connectorService(filepath.Dir(stateFile), store, plugins[index].Connector)
		}
	}
	return closedRepositoryGate{}
}

func openGitHubSession(ctx context.Context, forgeHost contracts.ForgeHost, credentials contracts.ForgeCredentials) (contracts.Forge, error) {
	return forgeport.Open(ctx, forgeport.KindGitHub, forgeHost, credentials)
}

func (p sessionPRs) grant(ctx context.Context, language i18n.Language, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	credentials, err := p.gate.ForgeCredentials(ctx, connectorCallerOf(p.store, principalOf(ctx)), repo, effect)
	if err != nil {
		return nil, p.failure(language, err)
	}
	return credentials, nil
}

func (p sessionPRs) admitSession(ctx context.Context, language i18n.Language, name string, sess state.Session, effect contracts.Effect) error {
	dir, err := p.workDir(language, name, sess)
	if err != nil {
		return err
	}
	repo, err := prOriginRepo(ctx, dir)
	if err != nil {
		return p.failure(language, err)
	}
	_, err = p.grant(ctx, language, repo, effect)
	return err
}
