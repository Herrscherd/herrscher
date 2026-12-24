package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestLinkedPersonNameIsTheNameOfThePersonHoldingTheLocalPrincipal(t *testing.T) {
	path := writeRawState(t, map[string]any{
		"people": []map[string]any{{"id": "ada", "name": "Ada Lovelace", "identities": []string{"local"}}},
	})
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.LinkedPersonName(); got != "Ada Lovelace" {
		t.Fatalf("LinkedPersonName() = %q, want the linked person's name", got)
	}
}

func TestLinkedPersonNameIsEmptyWhenNoPersonHoldsTheLocalPrincipal(t *testing.T) {
	path := writeRawState(t, map[string]any{
		"people": []map[string]any{{"id": "sam", "name": "Sam", "identities": []string{"chat:1"}}},
	})
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.LinkedPersonName(); got != "" {
		t.Fatalf("LinkedPersonName() = %q, want empty when no person is linked", got)
	}
}

func TestLinkedPersonNameOfAFreshStateIsTheSeededLocalPerson(t *testing.T) {
	st, err := LoadState(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := st.LinkedPersonName(); got != authz.LocalPersonID {
		t.Fatalf("LinkedPersonName() = %q on a fresh state, want the seeded local person's name %q", got, authz.LocalPersonID)
	}
}
