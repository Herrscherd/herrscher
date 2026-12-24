package connectioncmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

func TestListShowsTheAccountsTheStoreHolds(t *testing.T) {
	d := newDesk(t)
	d.maxProfile()
	text := d.mustRun(asOperator(t), verbList, args())
	if !strings.Contains(text, stored) || !strings.Contains(text, connection.SourceAccount) {
		t.Fatalf("list = %q, want the %s account row", text, stored)
	}
}

func TestListShowsAProviderKeyOfTheConfiguration(t *testing.T) {
	d := newDesk(t)
	d.keys.Providers = map[string]config.ProviderKeys{"testpool": {Sources: []config.KeySource{{Name: "main", Vault: "testpool-main"}}}}
	row, found := d.listed()["provider:testpool"]
	if !found || row.Type != backendfixture.Kind || row.Source != connection.SourceProvider {
		t.Fatalf("row = %+v, want the testpool key shown as a connection of the test backend", row)
	}
}

func TestListSaysThatNothingIsStored(t *testing.T) {
	if text := newDesk(t).mustRun(asOperator(t), verbList, args()); text == "" {
		t.Fatal("an empty list must answer something")
	}
}

func TestListCarriesNoSecretAndExactlyItsFields(t *testing.T) {
	const vaultSentinel, configSentinel, connectorSentinel = "herrscher-sentinel-vault-6a1f", "herrscher-sentinel-config-b02e", "herrscher-sentinel-connector-d934"
	d := newDesk(t, work)
	d.keys.Providers = map[string]config.ProviderKeys{"testpool": {Sources: []config.KeySource{{Name: configSentinel, Vault: "testpool-main"}}}}
	if err := vault.Edit(t.Context(), d.vaultDir, true, func(v *vault.Editor) error { return v.Set("testpool-main", "provider", vaultSentinel) }); err != nil {
		t.Fatal(err)
	}
	d.connector("perso", connectorSentinel)
	input := args()
	input.JSON = true
	text := d.mustRun(asOperator(t), verbList, input)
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

func TestDefaultMarksTheConnectionUntilItsAccountVanishes(t *testing.T) {
	d := newDesk(t)
	d.maxProfile()
	d.mustRun(asOperator(t), verbDefault, args(paramRef, stored))
	if !d.listed()[stored].Default {
		t.Fatalf("rows = %+v, want %s marked default", d.listed(), stored)
	}
	if err := os.RemoveAll(filepath.Join(d.accounts.Root, backendfixture.Kind, "max-1")); err != nil {
		t.Fatal(err)
	}
	if rows := d.listed(); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none once the account is gone", rows)
	}
}

func TestDefaultReplacesTheOneOfTheSameOwnerAndType(t *testing.T) {
	d := newDesk(t)
	for _, connID := range []string{mainConn, work} {
		d.mustRun(asOperator(t), verbAdd, args(paramRef, connID, paramDefault, flagOn))
	}
	if rows := d.listed(); !rows[work].Default || rows[mainConn].Default {
		t.Fatalf("rows = %+v, want %s alone as the default", rows, work)
	}
	d.mustRun(asOperator(t), verbDefault, args(paramRef, mainConn))
	if rows := d.listed(); !rows[mainConn].Default || rows[work].Default {
		t.Fatalf("rows = %+v, want %s alone as the default", rows, mainConn)
	}
	if got := d.store.DefaultConnection(authz.LocalPersonID, backendfixture.Kind, map[string]bool{mainConn: true, work: true}); got != mainConn {
		t.Fatalf("default = %q, want %s", got, mainConn)
	}
}

func TestAnUnknownConnectionIsReported(t *testing.T) {
	for _, verb := range []string{verbDefault, verbRemove} {
		if _, err := newDesk(t).run(asOperator(t), verb, args(paramRef, "testbackend:gone")); !errors.Is(err, connection.ErrUnknown) {
			t.Errorf("%s of an unknown connection gave %v, want ErrUnknown", verb, err)
		}
	}
}

func TestAConnectionMustBeNamed(t *testing.T) {
	for _, verb := range []string{verbAdd, verbDefault, verbLog, verbMove, verbRemove, verbRequest, verbRevoke, verbShare, verbUnshare} {
		if _, err := newDesk(t).run(asOperator(t), verb, args()); !errors.Is(err, errRefMissing) {
			t.Errorf("%s without a connection gave %v, want errRefMissing", verb, err)
		}
	}
}

func TestRemoveRefusesAStoredConnectionAndNamesThePath(t *testing.T) {
	d := newDesk(t)
	d.maxProfile()
	_, err := d.run(asOperator(t), verbRemove, args(paramRef, stored))
	if !errors.Is(err, connection.ErrManaged) || !strings.Contains(err.Error(), "account remove") {
		t.Fatalf("remove gave %v, want the managed refusal naming account remove", err)
	}
}

func TestRemoveForgetsTheConnectionAndEndsItsLeases(t *testing.T) {
	d := newDesk(t, work, mainConn)
	d.leases.running = []lease{{connection: work, session: "s1"}, {connection: mainConn, session: "s1"}}
	d.mustRun(asOperator(t), verbRemove, args(paramRef, work))
	if _, found := d.listed()[work]; found {
		t.Fatalf("%s is still listed after the remove", work)
	}
	if len(d.leases.running) != 1 || d.leases.running[0].connection != mainConn {
		t.Fatalf("leases = %+v, want only those of %s", d.leases.running, mainConn)
	}
}

func TestRemoveNeedsTheManageRight(t *testing.T) {
	d := newDesk(t, work)
	d.declare(play, ana)
	if _, err := d.run(asPerson(t, ana), verbRemove, args(paramRef, work)); !errors.Is(err, connection.ErrRight) {
		t.Fatalf("err = %v, want ErrRight", err)
	}
	if _, found := d.listed()[work]; !found {
		t.Fatal("the refused remove forgot the connection")
	}
	d.mustRun(asPerson(t, ana), verbRemove, args(paramRef, play))
	if _, found := d.listed()[play]; found {
		t.Fatal("the owner could not remove their connection")
	}
}

func TestAddDeclaresTheConnection(t *testing.T) {
	tests := []struct {
		name string
		ref  string
		want connection.Listed
	}{
		{name: "named", ref: work, want: connection.Listed{ID: work, Type: backendfixture.Kind, Owner: ana, Source: connection.SourceDeclared}},
		{name: "named after its owner", ref: backendfixture.Kind, want: connection.Listed{ID: backendfixture.Kind + ":" + ana, Type: backendfixture.Kind, Owner: ana, Source: connection.SourceDeclared}},
		{name: "connector", ref: forgeFamily + ":perso", want: connection.Listed{ID: forgeFamily + ":perso", Type: forgeFamily, Owner: ana, Source: connection.SourceDeclared}},
		{name: "connector named after its owner", ref: forgeFamily, want: connection.Listed{ID: forgeFamily + ":" + ana, Type: forgeFamily, Owner: ana, Source: connection.SourceDeclared}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDesk(t)
			d.mustRun(asOperator(t), verbAdd, args(paramRef, tt.ref, paramOwner, ana))
			if rows := d.listed(); len(rows) != 1 || rows[tt.want.ID] != tt.want {
				t.Fatalf("rows = %+v, want %+v alone", rows, tt.want)
			}
		})
	}
}

func TestAddRefusesAnIdentifierAlreadyListed(t *testing.T) {
	d := newDesk(t)
	d.maxProfile()
	d.connector("perso", "herrscher-connector-token")
	for _, ref := range []string{stored, forgeFamily + ":perso"} {
		if _, err := d.run(asOperator(t), verbAdd, args(paramRef, ref)); !errors.Is(err, connection.ErrExists) {
			t.Errorf("add of %s gave %v, want ErrExists", ref, err)
		}
	}
}

func TestAddRefusesAnUnknownOwnerAndAnUnknownType(t *testing.T) {
	d := newDesk(t)
	if _, err := d.run(asOperator(t), verbAdd, args(paramRef, work, paramOwner, "nobody")); !errors.Is(err, connection.ErrOwner) {
		t.Fatalf("add for an unknown owner gave %v, want ErrOwner", err)
	}
	if _, err := d.run(asOperator(t), verbAdd, args(paramRef, "slate:perso")); !errors.Is(err, connection.ErrType) {
		t.Fatalf("add of an unknown type gave %v, want ErrType", err)
	}
	if rows := d.listed(); len(rows) != 0 {
		t.Fatalf("rows = %+v, want nothing declared", rows)
	}
}

func TestAddWithoutAnOwnerNeedsAPersonBehindTheCaller(t *testing.T) {
	if _, err := newDesk(t).run(t.Context(), verbAdd, args(paramRef, work)); !errors.Is(err, errNobody) {
		t.Fatalf("err = %v, want the caller refused", err)
	}
}

func TestSubscriptionIsRecordedOnlyWhenAsked(t *testing.T) {
	d := newDesk(t)
	d.mustRun(asOperator(t), verbAdd, args(paramRef, work, paramSubscription, flagOn))
	d.mustRun(asOperator(t), verbAdd, args(paramRef, mainConn))
	if !d.store.ConnectionSubscription(work) || d.store.ConnectionSubscription(mainConn) || d.store.ConnectionSubscription("testbackend:missing") {
		t.Fatalf("only %s must be recorded as a subscription", work)
	}
}

func TestSubscriptionRefusesATokenAndStoresNothing(t *testing.T) {
	d := newDesk(t)
	_, err := d.run(asOperator(t), verbAdd, args(paramRef, work, paramSubscription, flagOn, paramToken, flagOn))
	if !errors.Is(err, errAuthConflict) {
		t.Fatalf("err = %v, want the subscription and token conflict", err)
	}
	if rows := d.listed(); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the refusal", rows)
	}
}

var errMarkNotWritten = errors.New("the mark was not written")

type ledgerWithoutSubscriptions struct {
	*state.State
}

func (ledgerWithoutSubscriptions) SetConnectionSubscription(string, bool) error {
	return errMarkNotWritten
}

func TestNothingStaysDeclaredWhenTheSubscriptionIsNotRecorded(t *testing.T) {
	d := newDesk(t)
	locked := false
	registry := connection.NewRegistry(connection.RegistryNeeds{
		Messages: clitext.NewMessages(), Directory: d.directory(), Rights: connection.NewRights(d.store, callers{store: d.store}),
		Ledger: ledgerWithoutSubscriptions{State: d.store}, Leases: d.leases, Tokens: d.tokens(),
		Lock: func(context.Context) (func(), error) {
			if locked {
				t.Fatal("the lock on the identifiers is taken twice")
			}
			locked = true
			return func() { locked = false }, nil
		},
	})
	_, err := registry.Declare(asOperator(t), connection.Declaration{Ref: work, Owner: ana, Subscription: true})
	if !errors.Is(err, errMarkNotWritten) {
		t.Fatalf("err = %v, want the failure to record the subscription", err)
	}
	if rows := d.listed(); locked || len(rows) != 0 {
		t.Fatalf("rows = %+v, locked = %v, want the connection rolled back and the lock released", rows, locked)
	}
}
