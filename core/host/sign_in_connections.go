package host

import (
	"context"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
)

var (
	ErrSignInConnectorMissing = errors.New("no connector of this build declares an interactive sign in with a host setting")
	errSignInKindMissing      = errors.New("the connector declares no interactive sign in with a host setting")
)

type SignInConnections struct {
	messages  *Messages
	statePath string
	connector *contracts.Connector
	kind      contracts.ConnectorKind
}

func TerminalSignIns() []SignInConnections {
	var signIns []SignInConnections
	for _, connector := range TerminalConnectors() {
		if sign, err := NewSignInConnections(DefaultStatePath(), connector); err == nil {
			signIns = append(signIns, sign)
		}
	}
	return signIns
}

func TerminalSignIn(family string) (SignInConnections, error) {
	for _, sign := range TerminalSignIns() {
		if sign.Family() == family {
			return sign, nil
		}
	}
	return SignInConnections{}, ErrSignInConnectorMissing
}

func NewSignInConnections(statePath string, connector *contracts.Connector) (SignInConnections, error) {
	kinds := connector.Kinds()
	index := slices.IndexFunc(kinds, func(kind contracts.ConnectorKind) bool {
		return kind.SignIn == contracts.SignInInteractive && kind.HostSetting != ""
	})
	if index < 0 {
		return SignInConnections{}, errSignInKindMissing
	}
	return SignInConnections{messages: NewMessages(), statePath: statePath, connector: connector, kind: kinds[index]}, nil
}

func (s SignInConnections) Family() string {
	return s.connector.Family()
}

func (s SignInConnections) DefaultHost() (contracts.ForgeHost, error) {
	return s.kind.ForgeHostOf(nil)
}

func (s SignInConnections) Pages() contracts.ConnectorPages {
	return s.kind.Pages
}

func (s SignInConnections) Connections(ctx context.Context) ([]connectors.ForgeConnection, error) {
	return s.service().ForgeConnections(ctx)
}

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
	text := strings.ToLower(forgeHost.String())
	family := s.connector.Family()
	if text == strings.ToLower(s.kind.DefaultHost) {
		return family
	}
	return family + "-" + signInHostCodes.Replace(text)
}

var signInHostCodes = strings.NewReplacer("-", "-h", ".", "-d", ":", "-c")
