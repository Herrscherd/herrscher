package connectors

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ForgeConnection is one admitted forge connection: its instance name, host and credentials.
type ForgeConnection struct {
	Name        string
	Host        contracts.ForgeHost
	Folders     []string
	Credentials contracts.ForgeCredentials
}

// ErrNoDefaultHost is returned when no kind of the connector names a default host.
var ErrNoDefaultHost = localized.NewSentinel(clitext.HostFaultConnectorNoDefaultHost, "no interactive sign in of this connector names a default host")

type boundForgeCredentials struct {
	host    contracts.ForgeHost
	key     string
	secrets contracts.ConnectorSecrets
}

// ForgeCredentials returns the credentials of the connection that covers repo for caller and effect.
func (s Service) ForgeCredentials(ctx context.Context, caller Caller, repo contracts.ForgeRepoRef, effect contracts.Effect) (contracts.ForgeCredentials, error) {
	instance, err := s.admitRepositoryWhere(ctx, caller, repo.Namespace()+"/"+repo.Name(), effect, s.onHost(repo.Host()))
	if err != nil {
		return nil, err
	}
	bound, err := s.bind(instance)
	if err != nil {
		return nil, err
	}
	return bound, nil
}

func (s Service) onHost(host contracts.ForgeHost) func(Instance) bool {
	return func(instance Instance) bool {
		connected, err := s.connectionHost(instance)
		return err == nil && connected == host
	}
}

// ForgeConnections lists every forge connection whose instance binds to a host, skipping the others.
func (s Service) ForgeConnections(_ context.Context) ([]ForgeConnection, error) {
	instances, err := s.catalog.Load()
	if err != nil {
		return nil, err
	}
	var connections []ForgeConnection
	for _, instance := range instances {
		bound, err := s.bind(instance)
		if err != nil {
			continue
		}
		connections = append(connections, ForgeConnection{Name: instance.Name, Host: bound.host, Folders: instance.Folders, Credentials: bound})
	}
	return connections, nil
}

func (s Service) bind(instance Instance) (boundForgeCredentials, error) {
	host, err := s.connectionHost(instance)
	if err != nil {
		return boundForgeCredentials{}, contracts.ErrForgeNotConnected
	}
	kind := s.kindOf(instance.Kind)
	key := soleSecret(kind)
	if kind.RenewsTokens() {
		key = contracts.ConnectorAccessToken
	}
	if key == "" {
		return boundForgeCredentials{}, contracts.ErrForgeNotConnected
	}
	secrets, err := s.secretsFor(instance)
	if err != nil {
		return boundForgeCredentials{}, contracts.ErrForgeNotConnected
	}
	return boundForgeCredentials{host: host, key: key, secrets: secrets}, nil
}

func (s Service) connectionHost(instance Instance) (contracts.ForgeHost, error) {
	kind := s.kindOf(instance.Kind)
	return kind.ForgeHostOf(instance.Settings)
}

// DefaultHost returns the default host of the first kind of the connector that declares a host setting.
func (s Service) DefaultHost() (contracts.ForgeHost, error) {
	kinds := s.connector.Kinds()
	for index := range kinds {
		if kinds[index].HostSetting != "" {
			return kinds[index].ForgeHostOf(nil)
		}
	}
	return contracts.ForgeHost{}, ErrNoDefaultHost
}

func (c boundForgeCredentials) Token(ctx context.Context, host contracts.ForgeHost) (contracts.ForgeToken, error) {
	if host != c.host {
		return contracts.ForgeToken{}, contracts.ErrForgeNotConnected
	}
	secret, err := c.secrets.Secret(ctx, c.key)
	if err != nil {
		if absentToken(err) {
			return contracts.ForgeToken{}, errors.Join(contracts.ErrForgeNotConnected, err)
		}
		return contracts.ForgeToken{}, err
	}
	return contracts.NewForgeToken(secret.Reveal(), "", contracts.TokenSourceSaved)
}

func absentToken(err error) bool {
	for _, absent := range []error{oauthflow.ErrReconnect, oauthflow.ErrNeedsSignIn, oauthflow.ErrNoTokens, contracts.ErrConnectorSecretMissing} {
		if errors.Is(err, absent) {
			return true
		}
	}
	return false
}

func (c boundForgeCredentials) Invalidate(context.Context, contracts.ForgeHost) {}
