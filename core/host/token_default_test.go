package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func noLiveConnections() (map[string]bool, error) {
	return make(map[string]bool), nil
}

func TestTokenDefaultHoldsOnlyForAClaudeDefaultWithAStoredToken(t *testing.T) {
	cases := []struct {
		name        string
		connID      string
		vendor      string
		withToken   bool
		makeDefault bool
		want        bool
	}{
		{"a claude default with a stored token", "claude:work", "claude", true, true, true},
		{"a claude default without a stored token", "claude:work", "claude", false, true, false},
		{"a claude connection that is not the default", "claude:work", "claude", true, false, false},
		{"a codex default with a stored token", "codex:work", "codex", true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := isolateTokenTest(t)
			if err := fx.store.AddDeclaredConnection(tc.connID, tc.vendor, state.LocalPersonID, tc.makeDefault, noLiveConnections); err != nil {
				t.Fatal(err)
			}
			if tc.withToken {
				if err := fx.tokens.store(t.Context(), tc.connID, claudeTokenSentinel); err != nil {
					t.Fatal(err)
				}
			}
			if got := tokenDefaultOf(fx.store)(t.Context(), state.LocalPersonID, tc.vendor); got != tc.want {
				t.Fatalf("tokenDefaultOf = %v, want %v", got, tc.want)
			}
		})
	}
}
