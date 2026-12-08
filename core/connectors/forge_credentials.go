package connectors

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/forgeport"
)

const settingHost = "host"

type boundForgeCredentials struct {
	host    contracts.ForgeHost
	key     string
	secrets instanceSecrets
}

func (s Service) ForgeCredentials(ctx context.Context, caller Caller, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	instance, err := s.AdmitRepository(ctx, caller, repo.Namespace()+"/"+repo.Name(), effect)
	if err != nil {
		return nil, err
	}
	host, err := connectionHost(instance)
	if err != nil || host != repo.Host() {
		s.record(ctx, caller, withPaths(Entry{Op: opRepository, Outcome: OutcomeRefused, Reason: "host"}, []string{repo.Host().String() + "/" + repo.Namespace() + "/" + repo.Name()}))
		return nil, ErrRepositoryRefused
	}
	key := soleSecret(s.kindOf(instance.Kind))
	if key == "" {
		return nil, contracts.ErrForgeNotConnected
	}
	return boundForgeCredentials{
		host:    host,
		key:     key,
		secrets: instanceSecrets{catalog: s.catalog, name: instance.Name, sole: key},
	}, nil
}

func connectionHost(instance Instance) (contracts.ForgeHost, error) {
	text, ok := instance.Settings[settingHost]
	if !ok || text == "" {
		text = forgeport.GitHubHost
	}
	return contracts.ParseForgeHost(text)
}

func (c boundForgeCredentials) Token(ctx context.Context, host contracts.ForgeHost) (contracts.ForgeToken, error) {
	if host != c.host {
		return contracts.ForgeToken{}, contracts.ErrForgeNotConnected
	}
	secret, err := c.secrets.Secret(ctx, c.key)
	if err != nil {
		return contracts.ForgeToken{}, contracts.ErrForgeNotConnected
	}
	return contracts.NewForgeToken(secret.Reveal(), "", contracts.TokenSourceSaved)
}

func (c boundForgeCredentials) Invalidate(context.Context, contracts.ForgeHost) {}
