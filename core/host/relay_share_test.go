package host

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const shareTestConnection = "testbackend:work"

func shareTestStore(t *testing.T, connections ...string) *state.State {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddPerson(state.Person{ID: state.LocalPersonID, Name: state.LocalPersonID, Identities: []string{state.LocalPersonID}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddPerson(state.Person{ID: "ana", Name: "ana", Identities: []string{"ana"}}); err != nil {
		t.Fatal(err)
	}
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	for _, connection := range connections {
		if err := store.AddDeclaredConnection(connection, "testbackend", state.LocalPersonID, false, live); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func putShareTest(t *testing.T, store *state.State, connID string, level contracts.Level) {
	t.Helper()
	live := func() (map[string]bool, error) { return make(map[string]bool), nil }
	share := connection.Share{Connection: connID, Kind: connection.ShareToPerson, Target: "ana", Level: level, Origin: connection.ShareOriginCommand, GrantedBy: state.LocalPersonID}
	if err := store.PutShare(share, live); err != nil {
		t.Fatal(err)
	}
}

func TestTheOwnerLeasesAsAdministrator(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	lease, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: state.LocalPersonID, Shares: newShareLedger(store)})
	if err != nil {
		t.Fatalf("relayLease: %v", err)
	}
	if lease.Level != contracts.LevelAdmin {
		t.Fatalf("owner level = %q, want %q", lease.Level, contracts.LevelAdmin)
	}
}

func TestANonOwnerWithoutShareIsRefused(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	_, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: "ana", Shares: newShareLedger(store)})
	if !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("err = %v, want errConnectionNotShared", err)
	}
}

func TestANonOwnerLeasesAtTheLevelOfItsShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelRead)
	lease, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: "ana", Shares: newShareLedger(store)})
	if err != nil {
		t.Fatalf("relayLease: %v", err)
	}
	if lease.Level != contracts.LevelRead {
		t.Fatalf("level = %q, want the share's %q", lease.Level, contracts.LevelRead)
	}
}

func TestIssuingALeaseUpdatesTheLastUseOfItsShare(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	putShareTest(t, store, shareTestConnection, contracts.LevelSend)
	when := time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC)
	ledger := newShareLedger(store)
	ledger.now = func() time.Time { return when }
	if _, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: "ana", Shares: ledger}); err != nil {
		t.Fatalf("relayLease: %v", err)
	}
	share, found := store.ShareOf(shareTestConnection, "ana")
	if !found || share.LastUsed == nil || !share.LastUsed.Equal(when) {
		t.Fatalf("share = %+v, want LastUsed %v after a lease", share, when)
	}
}

func TestANilLedgerKnowsOnlyTheLocalOwner(t *testing.T) {
	if _, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: state.LocalPersonID}); err != nil {
		t.Fatalf("local person without ledger: %v", err)
	}
	if _, err := relayLease(shareTestConnection, relayOwner{Session: "s1", Person: "ana"}); !errors.Is(err, errConnectionNotShared) {
		t.Fatalf("other person without ledger: err = %v, want errConnectionNotShared", err)
	}
}
