package mcpregistry

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/selftools"
)

type countingSessions struct {
	changes int
}

func (s *countingSessions) Known(string) error                      { return nil }
func (s *countingSessions) Person(string) (string, bool)            { return "", false }
func (s *countingSessions) HoldsToken(context.Context, string) bool { return false }
func (s *countingSessions) SignedIn(string)                         {}
func (s *countingSessions) ChangeMCPUse(_ context.Context, change func() error) error {
	s.changes++
	return change()
}

func selfToolsRegistry(t *testing.T, selfToolsOff bool) (*Registry, *state.State, *countingSessions) {
	t.Helper()
	keyring.MockInit()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(state.Session{Name: "s1"}, nil); err != nil {
		t.Fatal(err)
	}
	sessions := &countingSessions{}
	needs := Needs{
		Store:        store,
		Keeper:       NewKeeper(t.TempDir()),
		Sessions:     sessions,
		SelfToolsOff: func() bool { return selfToolsOff },
	}
	return New(needs), store, sessions
}

func refusalOf(err error) (Refusal, bool) {
	refused, ok := errors.AsType[*RefusedError](err)
	if !ok {
		return "", false
	}
	return refused.Refusal, true
}

func TestSelfToolsCutNeedsASession(t *testing.T) {
	reg, _, sessions := selfToolsRegistry(t, false)
	err := reg.Disable(t.Context(), selftools.ServerName, Target{})
	if got, ok := refusalOf(err); !ok || got != RefusedSelfToolsScope {
		t.Fatalf("Disable without session = %v, want RefusedSelfToolsScope", err)
	}
	if sessions.changes != 0 {
		t.Fatalf("a refused cut reached the sessions %d times", sessions.changes)
	}
}

func TestSelfToolsCutOfOneSessionStaysOnThatSession(t *testing.T) {
	reg, store, sessions := selfToolsRegistry(t, false)
	if err := reg.Disable(t.Context(), selftools.ServerName, Target{Session: "s1"}); err != nil {
		t.Fatal(err)
	}
	if !store.SelfToolsCut("s1") {
		t.Fatal("the session s1 is not cut after disable")
	}
	if sessions.changes != 1 {
		t.Fatalf("the cut reached the sessions %d times, want once", sessions.changes)
	}
}

func TestSelfToolsCanBeLiftedForOneSession(t *testing.T) {
	reg, store, _ := selfToolsRegistry(t, false)
	if err := reg.Disable(t.Context(), selftools.ServerName, Target{Session: "s1"}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Enable(t.Context(), selftools.ServerName, Target{Session: "s1"}); err != nil {
		t.Fatal(err)
	}
	if store.SelfToolsCut("s1") {
		t.Fatal("the session s1 stays cut after enable")
	}
}

func TestSelfToolsCannotBeLiftedWhileTurnedOffForEverySession(t *testing.T) {
	reg, store, sessions := selfToolsRegistry(t, false)
	if err := reg.Disable(t.Context(), selftools.ServerName, Target{Session: "s1"}); err != nil {
		t.Fatal(err)
	}
	off := New(Needs{Store: store, Keeper: NewKeeper(t.TempDir()), Sessions: sessions, SelfToolsOff: func() bool { return true }})
	err := off.Enable(t.Context(), selftools.ServerName, Target{Session: "s1"})
	if got, ok := refusalOf(err); !ok || got != RefusedSelfToolsOff {
		t.Fatalf("Enable while off for every session = %v, want RefusedSelfToolsOff", err)
	}
	if !store.SelfToolsCut("s1") {
		t.Fatal("the refused enable lifted the cut")
	}
}

func TestDisablingSelfToolsForOneSessionIsAllowedWhileTurnedOffForEverySession(t *testing.T) {
	reg, store, sessions := selfToolsRegistry(t, true)
	if err := reg.Disable(t.Context(), selftools.ServerName, Target{Session: "s1"}); err != nil {
		t.Fatalf("Disable while off for every session = %v", err)
	}
	if !store.SelfToolsCut("s1") || sessions.changes != 1 {
		t.Fatalf("cut = %t, changes = %d, want the session cut once", store.SelfToolsCut("s1"), sessions.changes)
	}
}

func TestSelfToolsCannotBeRegisteredAsAServer(t *testing.T) {
	reg, _, _ := selfToolsRegistry(t, false)
	err := reg.Add(t.Context(), Declaration{Name: selftools.ServerName, Transport: "stdio", Command: "x"})
	if got, ok := refusalOf(err); !ok || got != RefusedReserved {
		t.Fatalf("Add of %s = %v, want RefusedReserved", selftools.ServerName, err)
	}
}
