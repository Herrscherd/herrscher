package host

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func resourcelessConnector() *connector.Connector {
	kinds := []connector.Kind{{Name: connectorstest.KindPlain, Help: "fake.kind.plain"}}
	build := func(context.Context, connector.Config, connector.Secrets) (struct{}, error) {
		return struct{}{}, nil
	}
	draft := connector.OperationSpec{Name: "draft", Help: "fake.op.draft", Effect: contracts.EffectWrite}
	return connector.New("record", kinds, build,
		connector.NewOperation(draft, func(context.Context, struct{}, connector.OperationCall) (connector.OperationOutput, error) {
			return connector.OperationOutput{}, nil
		}))
}

func TestAConnectorWhoseOperationNamesNoResourceIsWarnedAtStartupInBothLanguages(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "connector record was left out: one of its operations names no resource, so access to what it touches cannot be granted. The plugin must name a resource for each of its operations"},
		{i18n.French, "le connecteur record a été écarté : une de ses opérations ne nomme aucune ressource, si bien que l'accès à ce qu'elle touche ne peut pas être accordé. Déclarez une ressource pour chaque opération du plugin"},
	}
	for _, tc := range cases {
		var warn bytes.Buffer
		options := Options{StatePath: filepath.Join(t.TempDir(), "state.json"), Connectors: []*connector.Connector{resourcelessConnector()}, Warnings: &warn, Language: tc.lang, DefaultLanguage: tc.lang}
		if accepted := options.acceptedConnectors(clitext.NewMessages()); len(accepted) != 0 {
			t.Fatalf("the connector without a resource was hosted in %v: %d", tc.lang, len(accepted))
		}
		if got := strings.TrimSpace(warn.String()); got != tc.want {
			t.Fatalf("startup warning in %v = %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestAConnectorWithItsResourcesIsNotWarnedAtStartup(t *testing.T) {
	var warn bytes.Buffer
	options := Options{StatePath: filepath.Join(t.TempDir(), "state.json"), Connectors: []*connector.Connector{connectorstest.New(t, "record").Connector()}, Warnings: &warn, Language: i18n.English, DefaultLanguage: i18n.English}
	if accepted := options.acceptedConnectors(clitext.NewMessages()); len(accepted) != 1 {
		t.Fatalf("the healthy connector was not hosted: %d", len(accepted))
	}
	if warn.Len() != 0 {
		t.Fatalf("a warning was printed for a healthy connector: %q", warn.String())
	}
}
