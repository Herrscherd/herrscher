package state

import (
	"path/filepath"
	"testing"
)

func TestSetPausedReasonPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.AddSessionInSlot(Session{Name: "game"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPausedReason("game", PausedCost); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := reloaded.FindSession("game")
	if got.PausedReason != PausedCost {
		t.Fatalf("want cost, got %q", got.PausedReason)
	}

	if err = s.SetPausedReason("game", 0); err != nil {
		t.Fatal(err)
	}
	reloaded2, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got2, _ := reloaded2.FindSession("game")
	if got2.PausedReason != 0 {
		t.Fatalf("want cleared, got %v", got2.PausedReason)
	}
}

func TestSetPausedReasonUnknownSessionIsNoop(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.SetPausedReason("ghost", PausedCost); err != nil {
		t.Fatalf("unknown session must be a silent no-op, got %v", err)
	}
}

func TestSetPausedReasonUnchangedIsNoop(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "game", PausedReason: PausedCost}, nil))
	if err := s.SetPausedReason("game", PausedCost); err != nil {
		t.Fatalf("unchanged reason must be a no-op, got %v", err)
	}
}
