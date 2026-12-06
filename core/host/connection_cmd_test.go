package host

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func connectionTestState(t *testing.T) *state.State {
	t.Helper()
	return state.NewState(filepath.Join(t.TempDir(), "state.json"))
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

func createTestProfile(t *testing.T, catalog connectionCatalog, vendor, name string) {
	t.Helper()
	profile, err := contracts.ParseProfileName(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: catalog.accounts}).Create(vendor, profile); err != nil {
		t.Fatal(err)
	}
}

func connectionInput(args map[string]string) contracts.Input {
	return contracts.Input{Args: args}
}

func TestListShowsTheAccountsTheStoreHolds(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "claude", "max-1")
	text, err := listConnections(newHostMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), catalog, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "claude:max-1") || !strings.Contains(text, connectionSourceAccount) {
		t.Fatalf("list = %q, want the claude:max-1 account row", text)
	}
}

func TestListShowsAProviderKeyOfTheConfiguration(t *testing.T) {
	catalog := connectionTestCatalog(t, `"anthropic":{"sources":[{"name":"main","vault":"anthropic-main"}]}`)
	rows := connectionRowsOf(t, catalog, connectionTestState(t))
	if len(rows) != 1 || rows[0].ID != "provider:anthropic" || rows[0].Type != contracts.VendorClaude || rows[0].Source != connectionSourceProvider {
		t.Fatalf("rows = %+v, want the anthropic key shown as the claude connection", rows)
	}
}

func TestListIsEmptyWhenNothingIsStored(t *testing.T) {
	text, err := listConnections(newHostMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), connectionTestCatalog(t, ""), false)
	if err != nil || text == "" {
		t.Fatalf("list = %q, %v; want the empty reply", text, err)
	}
}

func TestListJSONCarriesNoSecretField(t *testing.T) {
	catalog := connectionTestCatalog(t, `"anthropic":{"sources":[{"name":"main","vault":"anthropic-main"}]}`)
	text, err := listConnections(newHostMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), catalog, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "secret") || strings.Contains(text, "token") || strings.Contains(text, "key\"") {
		t.Fatalf("json = %s, must carry no secret", text)
	}
	var rows []connectionRow
	if err := json.Unmarshal([]byte(text), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("json = %s, %v; want one row", text, err)
	}
}

func TestDefaultMarksTheConnectionAndTheListShowsIt(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "claude", "max-1")
	st := connectionTestState(t)
	if _, err := defaultConnection(newHostMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "claude:max-1"})); err != nil {
		t.Fatal(err)
	}
	rows := connectionRowsOf(t, catalog, st)
	if len(rows) != 1 || !rows[0].Default {
		t.Fatalf("rows = %+v, want claude:max-1 marked default", rows)
	}
}

func TestDefaultRefusesAConnectionNoStoreHolds(t *testing.T) {
	_, err := defaultConnection(newHostMessages(), clitext.NewMessages(), i18n.English, connectionTestState(t), connectionTestCatalog(t, ""), connectionInput(map[string]string{connRefParam: "claude:gone"}))
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("default on an unknown connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestRemoveRefusesAStoredConnectionAndNamesThePath(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "claude", "max-1")
	_, err := removeConnection(newHostMessages(), catalog, connectionInput(map[string]string{connRefParam: "claude:max-1"}))
	if !errors.Is(err, errConnectionManaged) || !strings.Contains(err.Error(), "account remove") {
		t.Fatalf("rm gave %v, want the managed refusal naming account remove", err)
	}
}

func TestRemoveUnknownConnectionIsReported(t *testing.T) {
	_, err := removeConnection(newHostMessages(), connectionTestCatalog(t, ""), connectionInput(map[string]string{connRefParam: "claude:gone"}))
	if !errors.Is(err, state.ErrConnectionUnknown) {
		t.Fatalf("rm of an unknown connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestAMarkOfAVanishedAccountNoLongerShowsAsDefault(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "claude", "max-1")
	st := connectionTestState(t)
	if _, err := defaultConnection(newHostMessages(), clitext.NewMessages(), i18n.English, st, catalog, connectionInput(map[string]string{connRefParam: "claude:max-1"})); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(catalog.accounts, "claude", "max-1")); err != nil {
		t.Fatal(err)
	}
	if rows := connectionRowsOf(t, catalog, st); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none once the account is gone", rows)
	}
}

func connectionRowsOf(t *testing.T, catalog connectionCatalog, st *state.State) []connectionRow {
	t.Helper()
	entries, err := catalog.entries(newHostMessages())
	if err != nil {
		t.Fatal(err)
	}
	return connectionRows(sortedConnections(entries), st.SnapshotConnectionMarks())
}
