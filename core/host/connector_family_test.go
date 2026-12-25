package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func openConnectorFamily(t *testing.T, lang languageSource, store *state.State, partDir string, notices *noticeSlot, connector *contracts.Connector) *connectorFamily {
	t.Helper()
	family, err := newConnectorFamily(clitext.NewMessages(), lang, store, notices, connectorService(partDir, store, connector))
	if err != nil {
		t.Fatal(err)
	}
	return family
}

func hostOfFamily(name string, family *connectorFamily) *connectorHost {
	return &connectorHost{families: map[string]*connectorFamily{name: family}}
}

func hostOfService(service connectors.Service) *connectorHost {
	return hostOfFamily(sessionforgetest.ForgeKind, &connectorFamily{name: sessionforgetest.ForgeKind, service: service})
}

func remindingFamily(ledger *operatorpost.Ledger, notices *noticeSlot) *connectorFamily {
	return &connectorFamily{
		name:      noticeRunFamily,
		reminders: connectors.NewReminders(),
		operator:  connectorOperator{family: noticeRunFamily, notices: notices, ledger: ledger, messages: clitext.NewMessages()},
	}
}

func (f *connectorFamily) run(ctx context.Context, verb string, input contracts.Input) (contracts.Result, error) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Mount(contracts.Native(), f.commands.Node()); err != nil {
		return contracts.Result{}, err
	}
	return reg.Run(ctx, []string{f.name, verb}, input)
}
