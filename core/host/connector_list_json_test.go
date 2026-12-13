//go:build !windows

package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestConnectorListJSONIsTheShapeAPluginReads(t *testing.T) {
	partDir := t.TempDir()
	fake := connectorstest.New(t, "alpha")
	entry := connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"Projets"}, Default: connectors.AccessRead, Agents: map[string]connectors.Access{"agent-a": connectors.AccessWrite}}
	if err := connectors.Open(partDir, "alpha").Add(t.Context(), entry, nil, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	got := listConnectorJSON(t, partDir, fake)
	const want = `[{"name":"bravo","kind":"linked","folders":["Projets"],"default":"read","agents":{"agent-a":"write"}}]`
	if got != want {
		t.Fatalf("alpha list --json = %s, want %s", got, want)
	}
}

func TestConnectorListJSONIsAnEmptyArrayWhenNoInstance(t *testing.T) {
	got := listConnectorJSON(t, t.TempDir(), connectorstest.New(t, "alpha"))
	if got != "[]" {
		t.Fatalf("alpha list --json = %q, want []", got)
	}
}

func listConnectorJSON(t *testing.T, partDir string, fake *connectorstest.Fake) string {
	t.Helper()
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, partDir, &noticeSlot{}, fake.Connector())
	res, err := verbs.list(withLocalPrincipal(t.Context()), contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("alpha list --json: %v", err)
	}
	got, ok := res.Data().(string)
	if !ok {
		t.Fatalf("alpha list --json returned %T, want the JSON text", res.Data())
	}
	return got
}

func TestConnectorListJSONShowsAnAgentOnlyItsOwnAccess(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"Projets"}, Default: connectors.AccessRead, Agents: map[string]connectors.Access{"agent-a": connectors.AccessWrite}})
	got, err := rig.dispatch(t, "alpha", "list", "--json")
	if err != nil {
		t.Fatalf("alpha list --json: %v", err)
	}
	const want = `[{"name":"bravo","kind":"linked","folders":["Projets"],"default":"write"}]`
	if got != want {
		t.Fatalf("alpha list --json = %s, want %s", got, want)
	}
}
