package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
)

const GitHubAppInstallURL = "https://github.com/apps/herrscher-for-github/installations/new"

const gitHubInstanceStem = "github"

var (
	ErrGitHubConnectorMissing = errors.New("the github connector is not built in")
	errGitHubKindMissing      = errors.New("the github connector declares no interactive sign in with a host setting")
)

type GitHubConnections struct {
	messages  *Messages
	statePath string
	connector *contracts.Connector
	kind      contracts.ConnectorKind
}

func TerminalGitHub() (GitHubConnections, error) {
	for _, connector := range TerminalConnectors() {
		if connector.Family() == forgeport.KindGitHub {
			return NewGitHubConnections(DefaultStatePath(), connector)
		}
	}
	return GitHubConnections{}, ErrGitHubConnectorMissing
}

func NewGitHubConnections(statePath string, connector *contracts.Connector) (GitHubConnections, error) {
	kinds := connector.Kinds()
	index := slices.IndexFunc(kinds, func(kind contracts.ConnectorKind) bool {
		return kind.SignIn == contracts.SignInInteractive && kind.HostSetting != ""
	})
	if index < 0 {
		return GitHubConnections{}, errGitHubKindMissing
	}
	return GitHubConnections{messages: NewMessages(), statePath: statePath, connector: connector, kind: kinds[index]}, nil
}

func (g GitHubConnections) ClientID() string {
	return g.kind.Renewal.ClientID
}

func (g GitHubConnections) Connections(ctx context.Context) ([]connectors.ForgeConnection, error) {
	return g.service().ForgeConnections(ctx)
}

func (g GitHubConnections) Connect(ctx context.Context, forgeHost contracts.ForgeHost, folders []string, run contracts.SignInRun) error {
	name, err := contracts.ParseConnectorName(gitHubInstanceName(forgeHost))
	if err != nil {
		return err
	}
	instance := connectors.Instance{
		Name:     name.String(),
		Kind:     g.kind.Name,
		Folders:  folders,
		Settings: map[string]string{g.kind.HostSetting: forgeHost.String()},
	}
	return ConnectorTerminalAdd(ctx, g.messages, g.statePath, g.connector, name, func(commit ConnectorTerminalWrite) error {
		return ConnectorTerminalSignIn(ctx, g.service(), instance, run, commit)
	})
}

func (g GitHubConnections) Disconnect(ctx context.Context, forgeHost contracts.ForgeHost) (bool, connectors.RevocationOutcome, error) {
	connections, err := g.Connections(ctx)
	if err != nil {
		return false, connectors.RevocationNotRequired, err
	}
	for _, connection := range connections {
		if connection.Host == forgeHost {
			outcome, err := g.service().Remove(ctx, connection.Name)
			return true, outcome, err
		}
	}
	return false, connectors.RevocationNotRequired, nil
}

func (g GitHubConnections) service() connectors.Service {
	return ConnectorTerminalService(g.statePath, g.connector)
}

func gitHubInstanceName(forgeHost contracts.ForgeHost) string {
	text := strings.ToLower(forgeHost.String())
	if text == forgeport.GitHubHost {
		return gitHubInstanceStem
	}
	return gitHubInstanceStem + "-" + strings.NewReplacer(".", "-", ":", "-").Replace(text)
}
