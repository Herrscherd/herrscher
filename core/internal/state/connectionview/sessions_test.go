package connectionview

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	first   = backendfixture.Kind + ":first"
	second  = backendfixture.Kind + ":second"
	review  = "review"
	visitor = "visitor"
)

func declaredStore(t *testing.T) (*state.State, *connection.Directory) {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, person := range []string{authz.LocalPersonID, visitor} {
		if err := store.AddPerson(organisation.Person{ID: person, Name: person, Identities: []string{person}}); err != nil {
			t.Fatal(err)
		}
	}
	directory := connection.New(connection.Needs{
		Ledger:   store,
		Tokens:   connection.NewTokens(t.TempDir()),
		Accounts: accounts.Store{Root: t.TempDir()}.List,
		Keys:     func() (*config.KeysConfig, error) { return &config.KeysConfig{}, nil },
		PartDir:  t.TempDir(),
		Families: func() []string { return nil },
	})
	for _, connID := range []string{first, second} {
		if err := store.AddDeclaredConnection(connID, backendfixture.Kind, authz.LocalPersonID, false, directory.FoundIDs); err != nil {
			t.Fatal(err)
		}
	}
	return store, directory
}

func openSession(t *testing.T, store *state.State, sess state.Session) state.Session {
	t.Helper()
	sess.ChannelID = "c-" + sess.Name
	if err := store.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	opened, _ := store.FindSession(sess.Name)
	return opened
}

func TestASessionBoundToTheDefaultConnectionKeepsItUntilItCloses(t *testing.T) {
	store, directory := declaredStore(t)
	if err := store.SetDefaultConnection(first, backendfixture.Kind, directory.FoundIDs); err != nil {
		t.Fatal(err)
	}
	sess := openSession(t, store, state.Session{Person: authz.LocalPersonID, Name: review, Vendor: backendfixture.Kind})
	bound, err := Bind(store, directory, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != first {
		t.Fatalf("session connection = %q, want the default %s", bound.Connection, first)
	}
	if changed := store.SetDefaultConnection(second, backendfixture.Kind, directory.FoundIDs); changed != nil {
		t.Fatal(changed)
	}
	sess, _ = store.FindSession(review)
	again, err := Bind(store, directory, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if again.Connection != first {
		t.Fatalf("session connection = %q after the default moved, want the bound %s kept", again.Connection, first)
	}
	if persisted, _ := store.FindSession(review); persisted.Connection != first {
		t.Fatalf("persisted connection = %q, want %s", persisted.Connection, first)
	}
}

func TestASessionLosesAccessToTheConnectionOfAnOrganisationItsPersonIsNotIn(t *testing.T) {
	store, _ := declaredStore(t)
	if err := store.CreateOrg("guild", authz.LocalPersonID); err != nil {
		t.Fatal(err)
	}
	if err := store.MoveConnectionToOrg(first, "guild"); err != nil {
		t.Fatal(err)
	}
	openSession(t, store, state.Session{Person: authz.LocalPersonID, Name: "member", Connection: first})
	openSession(t, store, state.Session{Person: visitor, Name: "outsider", Connection: first})
	openSession(t, store, state.Session{Person: visitor, Name: "unbound"})
	for name, want := range map[string]bool{"member": true, "outsider": false, "unbound": true, "gone": true} {
		if got := KeepsAccess(store, name)(); got != want {
			t.Errorf("session %s keeps access = %v, want %v", name, got, want)
		}
	}
	if KeepsAccess(nil, "member") != nil {
		t.Error("a daemon without a store tests the access of its sessions")
	}
}

func TestAConnectorSeesTheWorktreeOfALocalSessionOnly(t *testing.T) {
	store, _ := declaredStore(t)
	openSession(t, store, state.Session{Person: visitor, Name: "near", Agent: "scout", Host: fleet.Local, Worktree: "/near"})
	openSession(t, store, state.Session{Person: visitor, Name: "far", Agent: "scout", Host: "attic", Worktree: "/far"})
	for name, worktree := range map[string]string{"near": "/near", "far": ""} {
		held, _ := store.FindSession(name)
		caller, err := ConnectorCallers{Store: store}.Caller(authz.SessionPrincipal(name))
		want := connectors.Caller{Session: name, Agent: "scout", Incarnation: held.Incarnation, Worktree: worktree}
		if err != nil || caller != want {
			t.Errorf("caller = %+v, %v, want %+v", caller, err, want)
		}
	}
	unknown, err := ConnectorCallers{Store: store}.Caller(authz.SessionPrincipal("gone"))
	if want := (connectors.Caller{Session: "gone"}); err != nil || unknown != want {
		t.Errorf("caller = %+v, %v, want %+v", unknown, err, want)
	}
}

func TestAnEnrolledInstanceBelongsToThePersonOfTheSession(t *testing.T) {
	store, directory := declaredStore(t)
	openSession(t, store, state.Session{Person: visitor, Name: "asking"})
	ownership := Ownership{Family: "drive", Store: store}
	asking := connectors.Caller{Session: "asking"}
	if err := ownership.CheckNew(asking, "box"); err != nil {
		t.Fatal(err)
	}
	if err := ownership.Claim(asking, "box", false); err != nil {
		t.Fatal(err)
	}
	if owner := store.ConnectionOwner(connection.ID("drive", "box")); owner != visitor {
		t.Fatalf("owner = %q, want %s", owner, visitor)
	}
	if err := store.AddDeclaredConnection(connection.ID("drive", "taken"), "drive", visitor, false, directory.FoundIDs); err != nil {
		t.Fatal(err)
	}
	if err := ownership.CheckNew(connectors.Caller{}, "taken"); !errors.Is(err, connection.ErrExists) {
		t.Fatalf("a declared connection taken as new = %v, want %v", err, connection.ErrExists)
	}
}
