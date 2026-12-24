package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionConnectionAdmitsOnlyAKeyOfTheVendor(t *testing.T) {
	fx := isolateTokenTest(t)
	messages := clitext.NewMessages()
	createTestProfile(t, fx.catalog, "max-1")
	live := fx.catalog.liveness(messages)
	for _, connID := range []string{"testbackend:key-1", "testbackend:sub-1"} {
		if err := fx.store.AddDeclaredConnection(connID, backendfixture.Kind, state.LocalPersonID, false, live); err != nil {
			t.Fatal(err)
		}
		if err := fx.tokens.store(t.Context(), connID, tokenSentinel); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.store.SetConnectionSubscription("testbackend:sub-1", true); err != nil {
		t.Fatal(err)
	}
	entries, err := connectionsOf(messages, fx.catalog, fx.store)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, vendor, connID string
		refused              bool
	}{
		{name: "an API key of the vendor", vendor: backendfixture.Kind, connID: "testbackend:key-1"},
		{name: "a subscription connection", vendor: backendfixture.Kind, connID: "testbackend:sub-1", refused: true},
		{name: "a subscription profile", vendor: backendfixture.Kind, connID: "testbackend:max-1", refused: true},
		{name: "an unknown connection", vendor: backendfixture.Kind, connID: "testbackend:ghost", refused: true},
		{name: "a key of another vendor", vendor: "otherkind", connID: "testbackend:key-1", refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := admitSessionConnection(t.Context(), messages, fx.store, entries, tt.vendor, tt.connID)
			if (err != nil) != tt.refused {
				t.Fatalf("admitSessionConnection(%q, %q) error = %v, refused want %v", tt.vendor, tt.connID, err, tt.refused)
			}
		})
	}
}

func TestSessionConnectionRefusesADeclaredKeyWithoutItsToken(t *testing.T) {
	fx := isolateTokenTest(t)
	messages := clitext.NewMessages()
	live := fx.catalog.liveness(messages)
	if err := fx.store.AddDeclaredConnection("testbackend:key-2", backendfixture.Kind, state.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	entries, err := connectionsOf(messages, fx.catalog, fx.store)
	if err != nil {
		t.Fatal(err)
	}
	err = admitSessionConnection(t.Context(), messages, fx.store, entries, backendfixture.Kind, "testbackend:key-2")
	if err == nil {
		t.Fatal("admitSessionConnection admitted a declared key holding no token in the vault")
	}
}
