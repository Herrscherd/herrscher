package connectorcmd

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type operatorAlone struct{}

func (operatorAlone) Caller(authz.Principal) (connectors.Caller, error) {
	return connectors.Operator(), nil
}

func (operatorAlone) Incarnation(string) string { return "" }

func needsOf(t *testing.T, lang i18n.Language, connector *contracts.Connector) Needs {
	t.Helper()
	service := connectors.NewService(connectors.Open(t.TempDir(), connector.Family()), connector)
	return Needs{
		Service:    service,
		Retirement: connectors.NewRetirement(service, connectors.NewReminders(), func(string) {}),
		Callers:    operatorAlone{},
		Reconnect:  func(context.Context, string, connectors.Instance) {},
		Messages:   clitext.NewMessages(),
		Language:   func() i18n.Language { return lang },
	}
}

func commandsFrom(t *testing.T, needs Needs) *Commands {
	t.Helper()
	commands, err := New(needs)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

func commandsOf(t *testing.T, lang i18n.Language, connector *contracts.Connector) *Commands {
	t.Helper()
	return commandsFrom(t, needsOf(t, lang, connector))
}
