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

// GitHubAppInstallURL is the page where the herrscher GitHub app is installed.
const GitHubAppInstallURL = "https://github.com/apps/herrscher-for-github/installations/new"

const gitHubInstanceStem = "github"

var (
	// ErrGitHubConnectorMissing is returned when the GitHub connector is not built into this binary.
	ErrGitHubConnectorMissing = errors.New("the github connector is not built in")
	errGitHubKindMissing      = errors.New("the github connector declares no interactive sign in with a host setting")
)

// GitHubConnections manages the GitHub connections of one host through the connector catalog.
type GitHubConnections struct {
	messages  *Messages
	statePath string
	connector *contracts.Connector
	kind      contracts.ConnectorKind
}

// TerminalGitHub returns the GitHub connections of the terminal, backed by the default state file.
func TerminalGitHub() (GitHubConnections, error) {
	for _, connector := range TerminalConnectors() {
		if connector.Family() == forgeport.KindGitHub {
			return NewGitHubConnections(DefaultStatePath(), connector)
		}
	}
	return GitHubConnections{}, ErrGitHubConnectorMissing
}

// NewGitHubConnections builds the GitHub connections on connector, storing their state at statePath.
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

// ClientID is the OAuth client identifier of the GitHub app, used to name its revocation page.
func (g GitHubConnections) ClientID() string {
	return g.kind.Renewal.ClientID
}

// Connections lists the GitHub connections that the catalog holds.
func (g GitHubConnections) Connections(ctx context.Context) ([]connectors.ForgeConnection, error) {
	return g.service().ForgeConnections(ctx)
}

// Connect signs in to forgeHost and stores the resulting connection, covering folders.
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

// Disconnect removes the connection to forgeHost and reports whether one existed and how its token was revoked.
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
	return gitHubInstanceStem + "-" + gitHubHostCodes.Replace(text)
}

var gitHubHostCodes = strings.NewReplacer("-", "-h", ".", "-d", ":", "-c")
