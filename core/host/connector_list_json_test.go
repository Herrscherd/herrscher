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
	got := listedAs(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"Projets"}, Default: connectors.AccessRead, Agents: map[string]connectors.Access{"agent-a": connectors.AccessWrite}})
	const want = `[{"name":"bravo","kind":"linked","folders":["Projets"],"default":"read","agents":{"agent-a":"write"}}]`
	if got != want {
		t.Fatalf("alpha list --json = %s, want %s", got, want)
	}
}

func TestConnectorListJSONIsAnEmptyArrayWhenNoInstance(t *testing.T) {
	if got := listedAs(t); got != "[]" {
		t.Fatalf("alpha list --json = %q, want []", got)
	}
}

func TestConnectorListJSONOmitsAnEmptyFolderList(t *testing.T) {
	got := listedAs(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead})
	const want = `[{"name":"bravo","kind":"linked","default":"read"}]`
	if got != want {
		t.Fatalf("alpha list --json = %s, want %s", got, want)
	}
}

func TestConnectorListJSONCarriesEveryAccessLevel(t *testing.T) {
	cases := []struct {
		name     string
		instance connectors.Instance
		want     string
	}{
		{"none", connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessNone}, `[{"name":"bravo","kind":"linked","default":"none"}]`},
		{"read", connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead}, `[{"name":"bravo","kind":"linked","default":"read"}]`},
		{"write", connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessWrite}, `[{"name":"bravo","kind":"linked","default":"write"}]`},
		{"send", connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessSend}, `[{"name":"bravo","kind":"linked","default":"send"}]`},
		{"an agent set to none", connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"Projets"}, Default: connectors.AccessSend, Agents: map[string]connectors.Access{"banned": connectors.AccessNone}}, `[{"name":"bravo","kind":"linked","folders":["Projets"],"default":"send","agents":{"banned":"none"}}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := listedAs(t, tc.instance); got != tc.want {
				t.Fatalf("alpha list --json = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestConnectorListJSONKeepsTheCatalogueOrder(t *testing.T) {
	got := listedAs(
		t,
		connectors.Instance{Name: "delta", Kind: connectorstest.KindLinked, Default: connectors.AccessRead},
		connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Default: connectors.AccessRead},
	)
	const want = `[{"name":"delta","kind":"linked","default":"read"},{"name":"bravo","kind":"linked","default":"read"}]`
	if got != want {
		t.Fatalf("alpha list --json = %s, want %s", got, want)
	}
}

func listedAs(t *testing.T, instances ...connectors.Instance) string {
	t.Helper()
	partDir := t.TempDir()
	catalog := connectors.Open(partDir, "alpha")
	for _, instance := range instances {
		if err := catalog.Add(t.Context(), instance, nil, ""); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	fake := connectorstest.New(t, "alpha")
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, partDir, &noticeSlot{}, fake.Connector())
	res, err := verbs.list(WithLocalOperator(t.Context()), contracts.Input{JSON: true})
	if err != nil {
		t.Fatalf("alpha list --json: %v", err)
	}
	got, ok := res.Data().(string)
	if !ok {
		t.Fatalf("alpha list --json returned %T, want the JSON text", res.Data())
	}
	return got
}
