package host

import (
	"context"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/statedir"
)

// TerminalConnectors returns the connectors the operator's terminal reaches:
// those of the plugins compiled in whose family names no verb of the client.
func TerminalConnectors() []*contracts.Connector {
	return hosted.Accept(pluginConnectors(), connectorGround(statedir.DefaultStatePath(), connectorcmd.ReservedFamilies()), func(string, error) {})
}

// ConnectorTerminalService is the service of connector on the catalogue
// beside the state at statePath, as the operator's terminal reaches it.
func ConnectorTerminalService(statePath string, connector *contracts.Connector) connectors.Service {
	return connectorService(filepath.Dir(statePath), nil, connector)
}

// ConnectorTerminal adds instances of connector from the operator's terminal, under the connection names of the state at statePath.
func ConnectorTerminal(messages *clitext.Messages, statePath string, connector *contracts.Connector) connectors.Terminal {
	names := stateConnectionNames{messages: messages, statePath: statePath, family: connector.Family()}
	return connectors.NewTerminal(ConnectorTerminalService(statePath, connector), names)
}

// TerminalSignIns lists the forge sign ins of every connector this terminal can run.
func TerminalSignIns(messages *clitext.Messages) []connectors.ForgeSignIn {
	var signIns []connectors.ForgeSignIn
	for _, connector := range TerminalConnectors() {
		if sign, err := connectors.NewForgeSignIn(ConnectorTerminal(messages, statedir.DefaultStatePath(), connector)); err == nil {
			signIns = append(signIns, sign)
		}
	}
	return signIns
}

type stateConnectionNames struct {
	messages  *clitext.Messages
	statePath string
	family    string
}

func (n stateConnectionNames) Check(instance string) error {
	store, err := state.ReadState(n.statePath)
	if err != nil {
		return err
	}
	connID := connection.ID(n.family, instance)
	return connection.Explain(n.messages, store.CheckNewConnection(connID, authz.LocalPersonID), connID)
}

func (n stateConnectionNames) Lock(ctx context.Context) (func(), error) {
	return connectionview.LockIDs(ctx, n.statePath)
}
