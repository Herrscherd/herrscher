package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

type commandedConnector struct {
	family   string
	commands *connectorcmd.Commands
}

func openConnectorFamily(t *testing.T, lang languageSource, store *state.State, partDir string, line operatorLine, conn *connector.Connector) commandedConnector {
	t.Helper()
	wiring := connectorWiring{messages: clitext.NewMessages(), lang: lang, store: store, line: line}
	commands, err := connectorcmd.New(wiring.commandNeeds(wiring.family(connectionview.Service(partDir, store, conn))))
	if err != nil {
		t.Fatal(err)
	}
	return commandedConnector{family: conn.Family(), commands: commands}
}

func (c commandedConnector) run(ctx context.Context, verb string, input command.Input) (contracts.Result, error) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Mount(command.Native(), c.commands.Node()); err != nil {
		return contracts.Result{}, err
	}
	return reg.Run(ctx, []string{c.family, verb}, input)
}

func mountConnectors(reg *cli.Registry, store *state.State, services []connectors.Service) hostedConnectors {
	return connectorWiring{messages: clitext.NewMessages(), lang: testLanguage(), store: store, line: offlineLine{}}.mount(reg, services)
}

type remindingConnector struct {
	*hosted.Family

	reminders *connectors.Reminders
}

func remindingFamily(t *testing.T, ledger *operatorpost.Ledger, line operatorLine) remindingConnector {
	t.Helper()
	catalog := connectors.Open(t.TempDir(), noticeRunFamily)
	return remindingOver(connectors.NewService(catalog, connectorstest.New(t, noticeRunFamily).Connector()), ledger, line)
}

func remindingOver(service connectors.Service, ledger *operatorpost.Ledger, line operatorLine) remindingConnector {
	reminders := connectors.NewReminders()
	return remindingConnector{reminders: reminders, Family: hosted.NewFamily(hosted.Needs{
		Service:   service,
		Voice:     line,
		Posts:     connectorPosts{line: line, ledger: ledger},
		Reminders: reminders,
		Sessions:  func() []string { return []string{"alpha"} },
		Texts:     clitext.NewMessages().External,
	})}
}

func familiesOf(conn remindingConnector) *hosted.Families {
	return hosted.NewFamilies([]*hosted.Family{conn.Family})
}

func hostOfService(service connectors.Service) *hosted.Families {
	return hosted.NewFamilies([]*hosted.Family{hosted.NewFamily(hosted.Needs{Service: service})})
}
