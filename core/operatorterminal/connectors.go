package operatorterminal

import (
	"context"
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/plugin"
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

// Connectors returns the connectors the operator's terminal reaches:
// those of the plugins compiled in whose family names no verb of the client.
func Connectors() []*connector.Connector {
	return hosted.Accept(hosted.Declared(plugin.Default.Connectors()), connectionview.Ground(statedir.DefaultStatePath(), connectorcmd.ReservedFamilies()), func(string, error) {})
}

// ConnectorService is the service of connector on the catalogue
// beside the state at statePath, as the operator's terminal reaches it.
func ConnectorService(statePath string, conn *connector.Connector) connectors.Service {
	return connectionview.Service(filepath.Dir(statePath), nil, conn)
}

// Connector adds instances of connector from the operator's terminal, under the connection names of the state at statePath.
func Connector(messages *clitext.Messages, statePath string, conn *connector.Connector) connectors.Terminal {
	names := connectionNames{messages: messages, statePath: statePath, family: conn.Family()}
	return connectors.NewTerminal(ConnectorService(statePath, conn), names)
}

// SignIns lists the forge sign ins of every connector this terminal can run.
func SignIns(messages *clitext.Messages) []connectors.ForgeSignIn {
	var signIns []connectors.ForgeSignIn
	for _, conn := range Connectors() {
		if sign, err := connectors.NewForgeSignIn(Connector(messages, statedir.DefaultStatePath(), conn)); err == nil {
			signIns = append(signIns, sign)
		}
	}
	return signIns
}

type connectionNames struct {
	messages  *clitext.Messages
	statePath string
	family    string
}

func (n connectionNames) Check(instance string) error {
	store, err := state.ReadState(n.statePath)
	if err != nil {
		return err
	}
	connID := connection.ID(n.family, instance)
	return connection.Explain(n.messages, store.CheckNewConnection(connID, authz.LocalPersonID), connID)
}

func (n connectionNames) Lock(ctx context.Context) (func(), error) {
	return connectionview.LockIDs(ctx, n.statePath)
}
