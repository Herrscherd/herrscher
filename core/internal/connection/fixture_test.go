package connection_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	alice       = "alice"
	bob         = "bob"
	orgName     = "vsk"
	forgeFamily = "testforge"
)

type fixture struct {
	*connection.Directory

	store    *state.State
	tokens   connection.Tokens
	accounts accounts.Store
	keys     *config.KeysConfig
	partDir  string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	keyring.MockInit()
	fx := &fixture{
		store:    state.NewState(filepath.Join(t.TempDir(), "state.json")),
		tokens:   connection.NewTokens(t.TempDir()),
		accounts: accounts.Store{Root: t.TempDir()},
		keys:     &config.KeysConfig{},
		partDir:  t.TempDir(),
	}
	for _, person := range []string{authz.LocalPersonID, alice, bob} {
		if err := fx.store.AddPerson(organisation.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	fx.Directory = connection.New(connection.Needs{
		Messages: clitext.NewMessages(),
		Ledger:   fx.store,
		Tokens:   fx.tokens,
		Accounts: fx.accounts.List,
		Keys:     func() (*config.KeysConfig, error) { return fx.keys, nil },
		PartDir:  fx.partDir,
		Families: func() []string { return []string{forgeFamily} },
	})
	return fx
}

func (fx *fixture) profile(t *testing.T, name string) string {
	t.Helper()
	profile, err := contracts.ParseProfileName(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fx.accounts.Create(backendfixture.Kind, profile); err != nil {
		t.Fatal(err)
	}
	return connection.ID(backendfixture.Kind, name)
}

func (fx *fixture) connector(t *testing.T, name string) string {
	t.Helper()
	instance := connectors.Instance{Name: name, Kind: forgeFamily}
	if err := connectors.Open(fx.partDir, forgeFamily).Add(t.Context(), instance, map[string]string{"token": "herrscher-connector-token"}, "token"); err != nil {
		t.Fatal(err)
	}
	return connection.ID(forgeFamily, name)
}

func (fx *fixture) declare(t *testing.T, name string) string {
	t.Helper()
	connID := connection.ID(backendfixture.Kind, name)
	if err := fx.store.AddDeclaredConnection(connID, backendfixture.Kind, authz.LocalPersonID, false, fx.FoundIDs); err != nil {
		t.Fatal(err)
	}
	return connID
}

func (fx *fixture) attach(t *testing.T, connID, owner string, byDefault bool) {
	t.Helper()
	if err := fx.store.AttachConnection(connID, backendfixture.Kind, owner, byDefault); err != nil {
		t.Fatal(err)
	}
}

func (fx *fixture) orgConnection(t *testing.T, connID string) {
	t.Helper()
	if err := fx.store.CreateOrg(orgName, alice); err != nil {
		t.Fatal(err)
	}
	fx.attach(t, connID, authz.LocalPersonID, false)
	if err := fx.store.MoveConnectionToOrg(connID, orgName); err != nil {
		t.Fatal(err)
	}
}

func (fx *fixture) bind(t *testing.T, person string) string {
	t.Helper()
	connID, err := fx.Bind(connection.Use{Person: person, Vendor: backendfixture.Kind}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return connID
}
