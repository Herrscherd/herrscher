package mcpview_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/mcpview"
)

func recordedSessions(t *testing.T) mcpview.Sessions {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Name: "alpha", Person: "alex", Agent: "scout", Parent: "lead"}, nil); err != nil {
		t.Fatalf("AddSessionInSlot: %v", err)
	}
	return mcpview.Sessions{Store: store}
}

func TestASessionIsGivenWithItsPersonAndItsServers(t *testing.T) {
	sessions := recordedSessions(t)
	if err := sessions.Known("alpha"); err != nil {
		t.Fatalf("Known = %v, want the recorded session", err)
	}
	if person, found := sessions.Person("alpha"); !found || person != "alex" {
		t.Fatalf("Person = %q, %t, want alex", person, found)
	}
	want := mcpregistry.Holder{Person: "alex", Scope: mcpregistry.Scope{Agent: "scout", Parent: "lead", Session: "alpha"}}
	if holder, found := sessions.Holder("alpha"); !found || holder != want {
		t.Fatalf("Holder = %+v, %t, want %+v", holder, found, want)
	}
}

func TestAnUnknownSessionHoldsNothing(t *testing.T) {
	sessions := recordedSessions(t)
	missing, isMissing := errors.AsType[*roster.NotFoundError](sessions.Known("beta"))
	if !isMissing || missing.Name != "beta" {
		t.Fatalf("Known = %v, want beta named as not found", missing)
	}
	if person, found := sessions.Person("beta"); found || person != "" {
		t.Fatalf("Person = %q, %t, want none", person, found)
	}
	if holder, found := sessions.Holder("beta"); found || holder != (mcpregistry.Holder{}) {
		t.Fatalf("Holder = %+v, %t, want none", holder, found)
	}
}
