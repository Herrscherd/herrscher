package connection_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

const secretToken = "herrscher-sentinel-testbackend-oauth-7c3d"

func (fx *fixture) lastUsed(t *testing.T, connID string) time.Time {
	t.Helper()
	for _, mark := range fx.store.SnapshotConnectionMarks() {
		if mark.ID == connID && mark.LastUsed != nil {
			return *mark.LastUsed
		}
	}
	t.Fatalf("no lastUsed mark for %s", connID)
	return time.Time{}
}

func TestASessionBoundToAVanishedConnectionIsReported(t *testing.T) {
	fx := newFixture(t)
	_, err := fx.Bind(connection.Use{Person: authz.LocalPersonID, Vendor: backendfixture.Kind, Connection: "testbackend:gone"}, time.Now())
	if !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("binding to a vanished connection gave %v, want ErrUnknown", err)
	}
}

func TestResolvingASessionTouchesItsConnectionAtMostOncePerMinute(t *testing.T) {
	fx := newFixture(t)
	connID := fx.profile(t, "max-1")
	fx.attach(t, connID, authz.LocalPersonID, true)
	first := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	bindAfter := func(elapsed time.Duration) {
		if _, err := fx.Bind(connection.Use{Person: authz.LocalPersonID, Vendor: backendfixture.Kind}, first.Add(elapsed)); err != nil {
			t.Fatal(err)
		}
	}
	bindAfter(0)
	bindAfter(20 * time.Second)
	if got := fx.lastUsed(t, connID); !got.Equal(first) {
		t.Fatalf("lastUsed = %v, want %v: a second resolution within the minute must not write", got, first)
	}
	bindAfter(90 * time.Second)
	if got := fx.lastUsed(t, connID); !got.Equal(first.Add(90 * time.Second)) {
		t.Fatalf("lastUsed = %v, want the resolution after a minute", got)
	}
}

func TestASessionWithNoDefaultOfItsTypeRunsWithoutAConnection(t *testing.T) {
	fx := newFixture(t)
	fx.attach(t, fx.profile(t, "max-1"), authz.LocalPersonID, true)
	connID, err := fx.Bind(connection.Use{Person: authz.LocalPersonID, Vendor: "otherkind"}, time.Now())
	if err != nil || connID != "" {
		t.Fatalf("bound = %q, %v; want no connection and no error", connID, err)
	}
}

func TestBindingAVendorSessionKeepsTheDefaultOfAConnectorType(t *testing.T) {
	fx := newFixture(t)
	hosted, account := fx.connector(t, "perso"), fx.profile(t, "max-1")
	if err := fx.store.SetDefaultConnection(hosted, forgeFamily, fx.FoundIDs); err != nil {
		t.Fatal(err)
	}
	if err := fx.store.SetDefaultConnection(account, backendfixture.Kind, fx.FoundIDs); err != nil {
		t.Fatal(err)
	}
	if got := fx.bind(t, authz.LocalPersonID); got != account {
		t.Fatalf("bound %q, want the default %q", got, account)
	}
	live, err := fx.FoundIDs()
	if err != nil {
		t.Fatal(err)
	}
	if fx.store.DefaultConnection(authz.LocalPersonID, forgeFamily, live) != hosted {
		t.Fatal("a vendor session binding must not prune the default mark of a connector")
	}
}

func TestNoSessionBindsAConnectorConnection(t *testing.T) {
	fx := newFixture(t)
	if err := fx.store.SetDefaultConnection(fx.connector(t, "perso"), forgeFamily, fx.FoundIDs); err != nil {
		t.Fatal(err)
	}
	if got := fx.bind(t, authz.LocalPersonID); got != "" {
		t.Fatalf("bound %q with only a connector default, want none: no session binds a connector connection", got)
	}
	declared := fx.declare(t, "work")
	if err := fx.store.SetDefaultConnection(declared, backendfixture.Kind, fx.FoundIDs); err != nil {
		t.Fatal(err)
	}
	if got := fx.bind(t, authz.LocalPersonID); got != declared {
		t.Fatalf("bound %q, want the default %q: the vendor lookup must still work beside a connector default", got, declared)
	}
}

func TestSessionConnectionAdmitsOnlyAKeyOfTheVendor(t *testing.T) {
	fx := newFixture(t)
	profile, key, subscription := fx.profile(t, "max-1"), fx.declare(t, "key-1"), fx.declare(t, "sub-1")
	for _, connID := range []string{key, subscription} {
		if err := fx.tokens.Store(t.Context(), connID, secretToken); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.store.SetConnectionSubscription(subscription, true); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, vendor, connID string
		refused              bool
	}{
		{name: "an API key of the vendor", vendor: backendfixture.Kind, connID: key},
		{name: "a subscription connection", vendor: backendfixture.Kind, connID: subscription, refused: true},
		{name: "a subscription profile", vendor: backendfixture.Kind, connID: profile, refused: true},
		{name: "an unknown connection", vendor: backendfixture.Kind, connID: "testbackend:ghost", refused: true},
		{name: "a key of another vendor", vendor: "otherkind", connID: key, refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := fx.Admit(t.Context(), tt.vendor, tt.connID); (err != nil) != tt.refused {
				t.Fatalf("Admit(%q, %q) error = %v, refused want %v", tt.vendor, tt.connID, err, tt.refused)
			}
		})
	}
}

func TestSessionConnectionRefusesADeclaredKeyWithoutItsToken(t *testing.T) {
	fx := newFixture(t)
	if err := fx.Admit(t.Context(), backendfixture.Kind, fx.declare(t, "key-2")); err == nil {
		t.Fatal("Admit accepted a declared key holding no token in the vault")
	}
}
