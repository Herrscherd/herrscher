package host

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

func connectionTestState(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddPerson(state.Person{ID: state.LocalPersonID, Name: state.LocalPersonID, Identities: []string{state.LocalPersonID}}); err != nil {
		t.Fatal(err)
	}
	return st
}

func connectionTestCatalog(t *testing.T, providers string) connectionCatalog {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	body := `{}`
	if providers != "" {
		body = `{"keys":{"providers":{` + providers + `}}}`
	}
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return connectionCatalog{accounts: filepath.Join(dir, "accounts"), configPath: configPath}
}

func createTestProfile(t *testing.T, catalog connectionCatalog, name string) {
	t.Helper()
	profile, err := contracts.ParseProfileName(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: catalog.accounts}).Create(backendfixture.Kind, profile); err != nil {
		t.Fatal(err)
	}
}

func connectionInput(args map[string]string) contracts.Input {
	return contracts.Input{Args: args}
}

func TestListShowsTheAccountsTheStoreHolds(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	text, err := listConnectionsRendered(t.Context(), clitext.NewMessages(), clitext.NewMessages(), connectionTestState(t), catalog, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "testbackend:max-1") || !strings.Contains(text, connectionSourceAccount) {
		t.Fatalf("list = %q, want the testbackend:max-1 account row", text)
	}
}

func TestListShowsAProviderKeyOfTheConfiguration(t *testing.T) {
	catalog := connectionTestCatalog(t, `"testpool":{"sources":[{"name":"main","vault":"testpool-main"}]}`)
	rows := connectionRowsOf(t, catalog, connectionTestState(t))
	if len(rows) != 1 || rows[0].ID != "provider:testpool" || rows[0].Type != backendfixture.Kind || rows[0].Source != connectionSourceProvider {
		t.Fatalf("rows = %+v, want the testpool key shown as the testbackend connection", rows)
	}
}

func TestListIsEmptyWhenNothingIsStored(t *testing.T) {
	text, err := listConnectionsRendered(t.Context(), clitext.NewMessages(), clitext.NewMessages(), connectionTestState(t), connectionTestCatalog(t, ""), false)
	if err != nil || text == "" {
		t.Fatalf("list = %q, %v; want the empty reply", text, err)
	}
}

func TestListCarriesNoSecretAndExactlyItsFields(t *testing.T) {
	const vaultSentinel = "herrscher-sentinel-vault-6a1f"
	const configSentinel = "herrscher-sentinel-config-b02e"
	const connectorSentinel = "herrscher-sentinel-connector-d934"
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	catalog := connectionTestCatalog(t, `"testpool":{"sources":[{"name":"`+configSentinel+`","vault":"testpool-main"}]}`)
	catalog.partDir = t.TempDir()
	catalog.families = []string{"testforge"}
	keyring.MockInit()
	if err := vault.Edit(t.Context(), vault.DefaultDir(), true, func(v *vault.Editor) error {
		return v.Set("testpool-main", "provider", vaultSentinel)
	}); err != nil {
		t.Fatal(err)
	}
	if err := connectors.Open(catalog.partDir, "testforge").Add(t.Context(), connectors.Instance{Name: "perso", Kind: "testforge"}, map[string]string{"token": connectorSentinel}, "token"); err != nil {
		t.Fatal(err)
	}
	st := connectionTestState(t)
	if err := st.AddDeclaredConnection("testbackend:work", backendfixture.Kind, state.LocalPersonID, true, catalog.liveness(clitext.NewMessages())); err != nil {
		t.Fatal(err)
	}
	text, err := listConnectionsRendered(t.Context(), clitext.NewMessages(), clitext.NewMessages(), st, catalog, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, sentinel := range []string{vaultSentinel, configSentinel, connectorSentinel} {
		if strings.Contains(text, sentinel) {
			t.Fatalf("json = %s, must carry no secret: found %s", text, sentinel)
		}
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &rows); err != nil {
		t.Fatalf("json = %s: %v", text, err)
	}
	if len(rows) != 3 {
		t.Fatalf("json = %s, want the provider, the connector and the declared connection", text)
	}
	for _, row := range rows {
		keys := make([]string, 0, len(row))
		for key := range row {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, []string{"default", "id", "owner", "source", "type"}) {
			t.Fatalf("row keys = %v, want exactly default, id, owner, source and type", keys)
		}
	}
}

func TestDefaultMarksTheConnectionAndTheListShowsIt(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	st := connectionTestState(t)
	if _, err := defaultConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:max-1"})); err != nil {
		t.Fatal(err)
	}
	rows := connectionRowsOf(t, catalog, st)
	if len(rows) != 1 || !rows[0].Default {
		t.Fatalf("rows = %+v, want testbackend:max-1 marked default", rows)
	}
}

func TestDefaultRefusesAConnectionNoStoreHolds(t *testing.T) {
	_, err := defaultConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), connectionTestCatalog(t, ""), connectionInput(map[string]string{connRefParam: "testbackend:gone"}))
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("default on an unknown connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestRemoveRefusesAStoredConnectionAndNamesThePath(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	err := removeConnection(clitext.NewMessages(), connectionTestState(t), catalog, connectionInput(map[string]string{connRefParam: "testbackend:max-1"}))
	if !errors.Is(err, errConnectionManaged) || !strings.Contains(err.Error(), "account remove") {
		t.Fatalf("remove gave %v, want the managed refusal naming account remove", err)
	}
}

func TestRemoveUnknownConnectionIsReported(t *testing.T) {
	err := removeConnection(clitext.NewMessages(), connectionTestState(t), connectionTestCatalog(t, ""), connectionInput(map[string]string{connRefParam: "testbackend:gone"}))
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("remove of an unknown connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestAMarkOfAVanishedAccountNoLongerShowsAsDefault(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	st := connectionTestState(t)
	if _, err := defaultConnection(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:max-1"})); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(catalog.accounts, backendfixture.Kind, "max-1")); err != nil {
		t.Fatal(err)
	}
	if rows := connectionRowsOf(t, catalog, st); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none once the account is gone", rows)
	}
}

func connectionRowsOf(t *testing.T, catalog connectionCatalog, st *state.State) []connectionRow {
	t.Helper()
	entries, err := connectionsOf(clitext.NewMessages(), catalog, st)
	if err != nil {
		t.Fatal(err)
	}
	return connectionRows(sortedConnections(entries), st.SnapshotConnectionMarks())
}

func liveSetOf(t *testing.T, catalog connectionCatalog, st *state.State) map[string]bool {
	t.Helper()
	entries, err := connectionsOf(clitext.NewMessages(), catalog, st)
	if err != nil {
		t.Fatal(err)
	}
	return liveConnections(entries)
}

func addTestConnector(t *testing.T, catalog connectionCatalog, instance, token string) {
	t.Helper()
	if err := connectors.Open(catalog.partDir, "testforge").Add(t.Context(), connectors.Instance{Name: instance, Kind: "testforge"}, map[string]string{"token": token}, "token"); err != nil {
		t.Fatal(err)
	}
}

func TestAddDeclaresAConnectionForItsOwnerAndTheListShowsIt(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if err := st.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work", connOwnerParam: "sam"})); err != nil {
		t.Fatal(err)
	}
	rows := connectionRowsOf(t, catalog, st)
	if len(rows) != 1 || rows[0].ID != "testbackend:work" || rows[0].Owner != "sam" || rows[0].Source != connectionSourceDeclared {
		t.Fatalf("rows = %+v, want testbackend:work owned by sam and declared", rows)
	}
}

func TestAddNamesTheConnectionAfterItsOwnerWhenNoNameIsGiven(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if err := st.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: backendfixture.Kind, connOwnerParam: "sam"})); err != nil {
		t.Fatal(err)
	}
	if rows := connectionRowsOf(t, catalog, st); len(rows) != 1 || rows[0].ID != backendfixture.Kind+":sam" {
		t.Fatalf("rows = %+v, want %s:sam", rows, backendfixture.Kind)
	}
}

func TestAddWithDefaultMakesTheConnectionTheDefaultOfItsOwner(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work"})); err != nil {
		t.Fatal(err)
	}
	if connectionRowsOf(t, catalog, st)[0].Default {
		t.Fatal("a connection added without --default must not be the default")
	}
	input := contracts.Input{Args: map[string]string{connRefParam: "testbackend:main", connDefaultParam: "true"}}
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, input); err != nil {
		t.Fatal(err)
	}
	defaults := make(map[string]bool)
	for _, row := range connectionRowsOf(t, catalog, st) {
		defaults[row.ID] = row.Default
	}
	if !defaults["testbackend:main"] || defaults["testbackend:work"] {
		t.Fatalf("defaults = %v, want testbackend:main alone as the default of its owner and type", defaults)
	}
}

func TestAddRefusesAnIdentifierAlreadyListed(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	_, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), catalog, connectionInput(map[string]string{connRefParam: "testbackend:max-1"}))
	if !errors.Is(err, state.ErrConnectionExists) {
		t.Fatalf("add over a stored account gave %v, want ErrConnectionExists", err)
	}
}

func TestAddRefusesAnOwnerNoPersonHolds(t *testing.T) {
	_, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), connectionTestCatalog(t, ""), connectionInput(map[string]string{connRefParam: "testbackend:work", connOwnerParam: "nobody"}))
	if !errors.Is(err, state.ErrUnknownPerson) {
		t.Fatalf("add for an unknown owner gave %v, want ErrUnknownPerson", err)
	}
}

func TestAddRefusesATypeThatIsNeitherAVendorNorAFamily(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	catalog.partDir = t.TempDir()
	catalog.families = []string{"testforge"}
	_, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), catalog, connectionInput(map[string]string{connRefParam: "slate:perso"}))
	if !errors.Is(err, errConnectionType) {
		t.Fatalf("add of a type that is neither a vendor nor a family gave %v, want the type refusal", err)
	}
}

func TestAddDeclaresAConnectorOfAKnownFamilyForItsOwner(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	catalog.partDir = t.TempDir()
	catalog.families = []string{"testforge"}
	st := connectionTestState(t)
	if err := st.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testforge", connOwnerParam: "sam", connDefaultParam: "true"})); err != nil {
		t.Fatal(err)
	}
	rows := connectionRowsOf(t, catalog, st)
	if len(rows) != 1 || rows[0].ID != "testforge:sam" || rows[0].Type != "testforge" || rows[0].Owner != "sam" || !rows[0].Default || rows[0].Source != connectionSourceDeclared {
		t.Fatalf("rows = %+v, want testforge:sam declared for sam and default", rows)
	}
}

func TestAddDeclaresANamedConnectorOfAKnownFamily(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	catalog.partDir = t.TempDir()
	catalog.families = []string{"inbox"}
	st := connectionTestState(t)
	if err := st.AddPerson(state.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "inbox:perso", connOwnerParam: "sam"})); err != nil {
		t.Fatal(err)
	}
	rows := connectionRowsOf(t, catalog, st)
	if len(rows) != 1 || rows[0].ID != "inbox:perso" || rows[0].Type != "inbox" || rows[0].Owner != "sam" || rows[0].Source != connectionSourceDeclared {
		t.Fatalf("rows = %+v, want inbox:perso declared for sam", rows)
	}
}

func TestAddRefusesAConnectorIdentifierAlreadyListed(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	catalog.partDir = t.TempDir()
	catalog.families = []string{"testforge"}
	addTestConnector(t, catalog, "perso", "herrscher-connector-token")
	_, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), catalog, connectionInput(map[string]string{connRefParam: "testforge:perso"}))
	if !errors.Is(err, state.ErrConnectionExists) {
		t.Fatalf("add over a connector instance gave %v, want ErrConnectionExists", err)
	}
}

func TestAddWithDefaultClearsTheDefaultItReplaces(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work", connDefaultParam: "true"})); err != nil {
		t.Fatal(err)
	}
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:main", connDefaultParam: "true"})); err != nil {
		t.Fatal(err)
	}
	defaults := make(map[string]bool)
	for _, row := range connectionRowsOf(t, catalog, st) {
		defaults[row.ID] = row.Default
	}
	if !defaults["testbackend:main"] || defaults["testbackend:work"] {
		t.Fatalf("defaults = %v, want testbackend:main alone as the default of its owner and type", defaults)
	}
	if got := st.DefaultConnection(state.LocalPersonID, backendfixture.Kind, liveSetOf(t, catalog, st)); got != "testbackend:main" {
		t.Fatalf("default = %q, want testbackend:main", got)
	}
}

func TestRemoveDeclaredConnectionRemovesIt(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work"})); err != nil {
		t.Fatal(err)
	}
	if err := removeConnection(clitext.NewMessages(), st, catalog, connectionInput(map[string]string{connRefParam: "testbackend:work"})); err != nil {
		t.Fatal(err)
	}
	if rows := connectionRowsOf(t, catalog, st); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the remove", rows)
	}
}
