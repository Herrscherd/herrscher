package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const keyHintSecret = "sk-ant-api03-Qw3rTyUiOpAsDfGhJkLzXcVbNm-middle-segment-4f2a"

func TestConnectionListJSONCarriesAKeyHintNotTheKey(t *testing.T) {
	fx := isolateTokenTest(t)
	messages := newHostMessages()
	live := fx.catalog.liveness(messages)
	if err := fx.store.AddDeclaredConnection("testbackend:key-1", backendfixture.Kind, state.LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := fx.tokens.store(t.Context(), "testbackend:key-1", keyHintSecret); err != nil {
		t.Fatal(err)
	}
	out, err := listConnections(t.Context(), messages, clitext.NewMessages(), i18n.English, fx.store, fx.catalog, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"keyHint":"sk-ant…4f2a"`) {
		t.Fatalf("connection list --json = %s, want the keyHint sk-ant…4f2a", out)
	}
	for _, leaked := range []string{keyHintSecret, "Qw3rTyUiOp", "middle-segment"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("connection list --json leaks %q: %s", leaked, out)
		}
	}
}

func TestKeyHintShowsAtMostThePrefixAndTheLastFourCharacters(t *testing.T) {
	tests := []struct {
		name, key, want string
	}{
		{name: "a vendor key keeps its prefix", key: keyHintSecret, want: "sk-ant…4f2a"},
		{name: "a short key has no hint", key: "sk-ant-short-4f2a", want: ""},
		{name: "a key without a vendor prefix shows only the tail", key: "abcdefghijklmnopqrstuvwxyz0123wxyz", want: "…wxyz"},
		{name: "a long first segment is not a prefix", key: "abcdefgh-ijklmnop-qrstuvwxyz0123wxyz", want: "…wxyz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keyHint(tt.key); got != tt.want {
				t.Fatalf("keyHint(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}
