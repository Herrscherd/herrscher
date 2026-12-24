package host

import (
	"context"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/internal/authz"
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
		if plugins[index].Connector.Family() == forgeport.Family() {
			return connectorService(filepath.Dir(stateFile), store, plugins[index].Connector)
		}
	}
	return closedRepositoryGate{}
}

func openForgeSession(ctx context.Context, forgeHost contracts.ForgeHost, credentials contracts.ForgeCredentials) (contracts.Forge, error) {
	return forgeport.Open(ctx, forgeport.Family(), forgeHost, credentials)
}

func (p sessionPRs) grant(ctx context.Context, language i18n.Language, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	caller, err := connectorCallerOf(p.store, authz.PrincipalFrom(ctx))
	if err != nil {
		return nil, p.failure(language, err)
	}
	credentials, err := p.gate.ForgeCredentials(ctx, caller, repo, effect)
	if err != nil {
		return nil, p.failure(language, err)
	}
	return credentials, nil
}

func (p sessionPRs) verifiedOrigin(ctx context.Context, language i18n.Language, dir string) (contracts.ForgeRepoRef, error) {
	repo, err := prOriginRepo(ctx, dir)
	if err != nil {
		return repo, p.failure(language, err)
	}
	if refusal := p.refusePRRedirection(ctx, language, dir); refusal != nil {
		return repo, refusal
	}
	return repo, nil
}

func (p sessionPRs) grantVerifiedOrigin(ctx context.Context, language i18n.Language, dir string, effect contracts.Effect) (contracts.ForgeRepoRef, contracts.ForgeCredentials, error) {
	repo, err := p.verifiedOrigin(ctx, language, dir)
	if err != nil {
		return repo, nil, err
	}
	credentials, err := p.grant(ctx, language, repo, effect)
	return repo, credentials, err
}

func (p sessionPRs) admitSession(ctx context.Context, language i18n.Language, name string, sess state.Session, effect contracts.Effect) error {
	dir, err := p.workDir(language, name, sess)
	if err != nil {
		return err
	}
	_, _, err = p.grantVerifiedOrigin(ctx, language, dir, effect)
	return err
}
