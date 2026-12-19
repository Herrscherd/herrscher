package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionConnectionAdmitsOnlyAKeyOfTheVendor(t *testing.T) {
	messages := newHostMessages()
	catalog := connectionTestCatalog(t, "")
	createTestProfile(t, catalog, "max-1")
	st := connectionTestState(t)
	live := catalog.liveness(messages)
	if err := st.AddDeclaredConnection("testbackend:key-1", backendfixture.Kind, state.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := st.AddDeclaredConnection("testbackend:sub-1", backendfixture.Kind, state.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := st.SetConnectionSubscription("testbackend:sub-1", true); err != nil {
		t.Fatal(err)
	}
	entries, err := connectionsOf(messages, catalog, st)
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
			err := admitSessionConnection(messages, st, entries, tt.vendor, tt.connID)
			if (err != nil) != tt.refused {
				t.Fatalf("admitSessionConnection(%q, %q) error = %v, refused want %v", tt.vendor, tt.connID, err, tt.refused)
			}
		})
	}
}
