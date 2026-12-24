package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/localized"
)

const accountTimeout = 15 * time.Second

var (
	// ErrSignInConnectorMissing is returned when no connector of this build declares an interactive sign in with a host setting.
	ErrSignInConnectorMissing = localized.NewSentinel(clitext.HostFaultSignInConnectorMissing, "no connector of this build declares an interactive sign in with a host setting")
	errSignInKindMissing      = localized.NewSentinel(clitext.HostFaultSignInKindMissing, "the connector declares no interactive sign in with a host setting")
)

// SignInConnections is the interactive sign in of one connector family, as run from a terminal.
type SignInConnections struct {
	messages  *clitext.Messages
	statePath string
	connector *contracts.Connector
	kind      contracts.ConnectorKind
}

// TerminalSignIns lists the interactive sign ins of every connector this terminal can run.
func TerminalSignIns(messages *clitext.Messages) []SignInConnections {
	var signIns []SignInConnections
	for _, connector := range TerminalConnectors() {
		if sign, err := NewSignInConnections(messages, DefaultStatePath(), connector); err == nil {
			signIns = append(signIns, sign)
		}
	}
	return signIns
}

// TerminalSignIn returns the interactive sign in of the connector family, or ErrSignInConnectorMissing.
func TerminalSignIn(messages *clitext.Messages, family string) (SignInConnections, error) {
	signIns := TerminalSignIns(messages)
	for index := range signIns {
		if signIns[index].Family() == family {
			return signIns[index], nil
		}
	}
	return SignInConnections{}, ErrSignInConnectorMissing
}

// NewSignInConnections binds the interactive sign in of a connector to the state file at statePath.
func NewSignInConnections(messages *clitext.Messages, statePath string, connector *contracts.Connector) (SignInConnections, error) {
	kinds := connector.Kinds()
	index := slices.IndexFunc(kinds, func(kind contracts.ConnectorKind) bool {
		return kind.SignIn == contracts.SignInInteractive && kind.HostSetting != ""
	})
	if index < 0 {
		return SignInConnections{}, errSignInKindMissing
	}
	return SignInConnections{messages: messages, statePath: statePath, connector: connector, kind: kinds[index]}, nil
}

// Family returns the connector family of the sign in.
func (s SignInConnections) Family() string {
	return s.connector.Family()
}

// DefaultHost returns the host the sign in uses when none is given.
func (s SignInConnections) DefaultHost() (contracts.ForgeHost, error) {
	return s.kind.ForgeHostOf(nil)
}

// Pages returns the install and revoke pages the sign in declares.
func (s SignInConnections) Pages() contracts.ConnectorPages {
	return s.kind.Pages
}

// Connections lists the forge connections of the connector family.
func (s SignInConnections) Connections(ctx context.Context) ([]connectors.ForgeConnection, error) {
	return s.service().ForgeConnections(ctx)
}

// Connect signs the connector family in to forgeHost, for the folders it covers.
func (s SignInConnections) Connect(ctx context.Context, forgeHost contracts.ForgeHost, folders []string, run contracts.SignInRun) error {
	name, err := contracts.ParseConnectorName(s.instanceName(forgeHost))
	if err != nil {
		return err
	}
	instance := connectors.Instance{
		Name:     name.String(),
		Kind:     s.kind.Name,
		Folders:  folders,
		Settings: map[string]string{s.kind.HostSetting: forgeHost.String()},
	}
	return ConnectorTerminalAdd(ctx, s.messages, s.statePath, s.connector, name, func(commit ConnectorTerminalWrite) error {
		return ConnectorTerminalSignIn(ctx, s.service(), instance, run, commit)
	})
}

// Disconnect removes the connection bound to forgeHost and reports whether one was found.
func (s SignInConnections) Disconnect(ctx context.Context, forgeHost contracts.ForgeHost) (bool, connectors.RevocationOutcome, error) {
	connections, err := s.Connections(ctx)
	if err != nil {
		return false, connectors.RevocationNotRequired, err
	}
	for _, connection := range connections {
		if connection.Host == forgeHost {
			outcome, err := s.service().Remove(ctx, connection.Name)
			return true, outcome, err
		}
	}
	return false, connectors.RevocationNotRequired, nil
}

func (s SignInConnections) service() connectors.Service {
	return ConnectorTerminalService(s.statePath, s.connector)
}

func (s SignInConnections) instanceName(forgeHost contracts.ForgeHost) string {
	text := forgeHost.String()
	family := s.connector.Family()
	if strings.EqualFold(text, s.kind.DefaultHost) {
		return family
	}
	return family + "-" + strings.NewReplacer("-", "-h", ".", "-d", ":", "-c").Replace(strings.ToLower(text))
}

// HelpKey returns the help key the kind declares for its name.
func (s SignInConnections) HelpKey() string {
	return s.kind.Help
}

// HostSetting returns the setting that names the host a connection serves.
func (s SignInConnections) HostSetting() string {
	return s.kind.HostSetting
}

// Settings returns the settings the operator types to add a connection, never a secret.
func (s SignInConnections) Settings() []contracts.ConnectorSetting {
	return slices.DeleteFunc(slices.Clone(s.kind.Settings), func(setting contracts.ConnectorSetting) bool {
		return setting.Secret || setting.SignInOnly
	})
}

// LoginCommand returns the command line that adds a connection of the family.
func (s SignInConnections) LoginCommand() []string {
	return []string{s.Family(), connectorcmd.VerbAdd}
}

// ForgeAccount is the state of the account a sign in holds on one forge host.
type ForgeAccount struct {
	Connected   bool
	Source      contracts.TokenSource
	Credentials contracts.ForgeCredentials
}

// Account reports whether a connection on forgeHost holds a usable token, bounded by accountTimeout.
func (s SignInConnections) Account(ctx context.Context, forgeHost contracts.ForgeHost) (ForgeAccount, error) {
	connections, err := s.Connections(ctx)
	if err != nil {
		return ForgeAccount{}, err
	}
	bounded, cancel := context.WithTimeout(ctx, accountTimeout)
	defer cancel()
	return accountOf(bounded, connections, forgeHost)
}

func accountOf(ctx context.Context, connections []connectors.ForgeConnection, forgeHost contracts.ForgeHost) (ForgeAccount, error) {
	connection, found := connectionOf(connections, forgeHost)
	if !found {
		return ForgeAccount{}, nil
	}
	token, err := connection.Credentials.Token(ctx, forgeHost)
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		return ForgeAccount{}, nil
	}
	if err != nil {
		return ForgeAccount{}, err
	}
	return ForgeAccount{Connected: true, Source: token.Source(), Credentials: connection.Credentials}, nil
}

func connectionOf(connections []connectors.ForgeConnection, forgeHost contracts.ForgeHost) (connectors.ForgeConnection, bool) {
	for _, connection := range connections {
		if connection.Host == forgeHost {
			return connection, true
		}
	}
	return connectors.ForgeConnection{}, false
}
