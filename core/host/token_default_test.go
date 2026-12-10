package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func noLiveConnections() (map[string]bool, error) {
	return make(map[string]bool), nil
}

func TestTokenDefaultHoldsOnlyForADefaultWithAStoredToken(t *testing.T) {
	cases := []struct {
		name        string
		connID      string
		vendor      string
		withToken   bool
		makeDefault bool
		want        bool
	}{
		{"a default with a stored token", backendfixture.Kind + ":work", backendfixture.Kind, true, true, true},
		{"a default without a stored token", backendfixture.Kind + ":work", backendfixture.Kind, false, true, false},
		{"a connection that is not the default", backendfixture.Kind + ":work", backendfixture.Kind, true, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := isolateTokenTest(t)
			if err := fx.store.AddDeclaredConnection(tc.connID, tc.vendor, state.LocalPersonID, tc.makeDefault, noLiveConnections); err != nil {
				t.Fatal(err)
			}
			if tc.withToken {
				if err := fx.tokens.store(t.Context(), tc.connID, tokenSentinel); err != nil {
					t.Fatal(err)
				}
			}
			if got := tokenDefaultOf(fx.store)(t.Context(), state.LocalPersonID, tc.vendor); got != tc.want {
				t.Fatalf("tokenDefaultOf = %v, want %v", got, tc.want)
			}
		})
	}
}
