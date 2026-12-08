package connectors

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type boundForgeCredentials struct {
	host    contracts.ForgeHost
	key     string
	secrets instanceSecrets
}

// ForgeCredentials returns the token of the connection that covers repo at the effect asked, or refuses.
func (s Service) ForgeCredentials(ctx context.Context, caller Caller, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	instance, err := s.AdmitRepository(ctx, caller, repo.Namespace()+"/"+repo.Name(), effect)
	if err != nil {
		return nil, err
	}
	key := soleSecret(s.kindOf(instance.Kind))
	if key == "" {
		return nil, contracts.ErrForgeNotConnected
	}
	return boundForgeCredentials{
		host:    repo.Host(),
		key:     key,
		secrets: instanceSecrets{catalog: s.catalog, name: instance.Name, sole: key},
	}, nil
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
