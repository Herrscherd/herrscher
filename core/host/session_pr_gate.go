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
	AdmitRepository(ctx context.Context, caller connectors.Caller, repository string, effect contracts.Effect) (connectors.Instance, error)
}

type closedRepositoryGate struct{}

func (closedRepositoryGate) AdmitRepository(context.Context, connectors.Caller, string, contracts.Effect) (connectors.Instance, error) {
	return connectors.Instance{}, connectors.ErrRepositoryRefused
}

func forgeRepositoryGate(stateFile string, store *state.State) repositoryGate {
	for _, plugin := range contracts.Default.Connectors() {
		if plugin.Connector.Family() == forgeport.KindGitHub {
			return connectorService(filepath.Dir(stateFile), store, plugin.Connector)
		}
	}
	return closedRepositoryGate{}
}

func (p sessionPRs) admit(ctx context.Context, language i18n.Language, repo contracts.ForgeRepoRef, effect contracts.Effect) error {
	if _, err := p.gate.AdmitRepository(ctx, connectorCallerOf(p.store, principalOf(ctx)), repo.Namespace()+"/"+repo.Name(), effect); err != nil {
		return p.failure(language, err)
	}
	return nil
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
	return p.admit(ctx, language, repo, effect)
}
