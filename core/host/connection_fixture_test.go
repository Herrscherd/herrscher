package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

const (
	shareTestOwnedByAna = "testbackend:ana"
	tokenSentinel       = "herrscher-sentinel-testbackend-oauth-7c3d"
)

func connectionTestState(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddPerson(organisation.Person{ID: authz.LocalPersonID, Name: authz.LocalPersonID, Identities: []string{authz.LocalPersonID}}); err != nil {
		t.Fatal(err)
	}
	return st
}

func connectionTestCatalog(t *testing.T) connectionSources {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return connectionSources{accounts: filepath.Join(dir, "accounts"), configPath: configPath}
}

func (s connectionSources) over(store *state.State) *connection.Directory {
	return s.directory(clitext.NewMessages(), store)
}

func createTestProfile(t *testing.T, catalog connectionSources, name string) {
	t.Helper()
	profile, err := contracts.ParseProfileName(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: catalog.accounts}).Create(backendfixture.Kind, profile); err != nil {
		t.Fatal(err)
	}
}

func connectionTestRegistry(t *testing.T, store *state.State, catalog connectionSources, leases *relay.Hub, access *connection.Access) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	family := connectionFamily{
		messages:  clitext.NewMessages(),
		lang:      fixedLanguage(i18n.English),
		store:     store,
		directory: catalog.over(store),
		relay:     leases,
		access:    access,
		secrets:   vaultcmd.StandardConsole(),
		tokens:    connection.StoredTokens(),
	}
	if err := mountConnectionFamily(reg, family); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runConnection(ctx context.Context, reg *cli.Registry, verb string, args map[string]string, rest ...string) error {
	_, err := reg.Run(ctx, []string{nsConnection, verb}, command.Input{Args: args, Rest: rest})
	return err
}

func connectionRowsOf(t *testing.T, catalog connectionSources, store *state.State) []connection.Listed {
	t.Helper()
	rows, err := connection.NewRegistry(connection.RegistryNeeds{Directory: catalog.over(store), Ledger: store}).List()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func principalCtx(t *testing.T, id string) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), authz.Principal{ID: id})
}

func addShareTestConnectionOwnedBy(t *testing.T, store *state.State, connID, owner string) {
	t.Helper()
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	if err := store.AddDeclaredConnection(connID, backendfixture.Kind, owner, false, live); err != nil {
		t.Fatal(err)
	}
}

func shareTestRelay(t *testing.T) (*relay.Hub, *keyproxy.Proxy) {
	t.Helper()
	proxy := relayTestProxy(t)
	grantRelayed(t, proxy, shareTestConnection)
	leases := relay.New(proxy, nil)
	return leases, proxy
}

func grantAna(t *testing.T, proxy *keyproxy.Proxy) {
	t.Helper()
	lease := keyproxy.Lease{Connection: shareTestConnection, Session: "s-ana", Person: "ana", Level: contracts.LevelRead, TTL: time.Hour}
	if _, err := proxy.Grant(relayTestRoute(t), lease); err != nil {
		t.Fatalf("Grant: %v", err)
	}
}

type tokenFixture struct {
	catalog  connectionSources
	store    *state.State
	tokens   connection.Tokens
	accounts string
}

func isolateTokenTest(t *testing.T) tokenFixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	keyring.MockInit()
	catalog := connectionTestCatalog(t)
	return tokenFixture{
		catalog:  catalog,
		store:    connectionTestState(t),
		tokens:   connection.StoredTokens(),
		accounts: catalog.accounts,
	}
}

func (fx tokenFixture) standing() *connection.Standing {
	return connection.NewStanding(fx.store, time.Now)
}

func (fx tokenFixture) declareWithToken(t *testing.T, connID string) {
	t.Helper()
	addShareTestConnectionOwnedBy(t, fx.store, connID, authz.LocalPersonID)
	if err := fx.tokens.Store(t.Context(), connID, tokenSentinel); err != nil {
		t.Fatal(err)
	}
}
