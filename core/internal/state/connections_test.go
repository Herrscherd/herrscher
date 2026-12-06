package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newConnectionState(t *testing.T) *State {
	t.Helper()
	return NewState(filepath.Join(t.TempDir(), "state.json"))
}

func liveSet(ids ...string) map[string]bool {
	live := make(map[string]bool, len(ids))
	for _, id := range ids {
		live[id] = true
	}
	return live
}

func TestSetDefaultMarksOneConnectionPerType(t *testing.T) {
	s := newConnectionState(t)
	live := liveSet("claude:max-1", "claude:max-2")
	if err := s.SetDefaultConnection("claude:max-1", "claude", live); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:max-2", "claude", live); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection("claude", live); got != "claude:max-2" {
		t.Fatalf("default = %q, want claude:max-2 after the default moved", got)
	}
}

func TestSetDefaultRefusesAConnectionNoStoreHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:gone", "claude", liveSet("claude:max-1")); !errors.Is(err, ErrConnectionUnknown) {
		t.Fatalf("a default on an unknown connection must be refused, got %v", err)
	}
}

func TestDefaultIgnoresMarksOfConnectionsThatNoLongerExist(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:max-1", "claude", liveSet("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection("claude", liveSet()); got != "" {
		t.Fatalf("default = %q, want none once the account is gone", got)
	}
}

func TestAWriteDropsMarksOfConnectionsThatNoLongerExist(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:old", "claude", liveSet("claude:old")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:new", "claude", liveSet("claude:new")); err != nil {
		t.Fatal(err)
	}
	marks := s.SnapshotConnectionMarks()
	if len(marks) != 1 || marks[0].ID != "claude:new" {
		t.Fatalf("marks = %+v, want only claude:new after the next write", marks)
	}
}

func TestTouchWritesAtMostOncePerMinute(t *testing.T) {
	s := newConnectionState(t)
	live := liveSet("claude:max-1")
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	if err := s.TouchConnection("claude:max-1", "claude", live, start); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchConnection("claude:max-1", "claude", live, start.Add(59*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := s.SnapshotConnectionMarks()[0].LastUsed; !got.Equal(start) {
		t.Fatalf("lastUsed = %v, want %v: a touch within the minute must not move it", got, start)
	}
	if err := s.TouchConnection("claude:max-1", "claude", live, start.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := s.SnapshotConnectionMarks()[0].LastUsed; !got.Equal(start.Add(time.Minute)) {
		t.Fatalf("lastUsed = %v, want it moved after a full minute", got)
	}
}

func TestTouchRefusesAConnectionNoStoreHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.TouchConnection("claude:gone", "claude", liveSet(), time.Now()); !errors.Is(err, ErrConnectionUnknown) {
		t.Fatalf("a touch on an unknown connection must be refused, got %v", err)
	}
}

func TestConnectionUserNamesTheSessionBoundToIt(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddSession(Session{Name: "alpha", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionConnection("alpha", "connector:drive:work"); err != nil {
		t.Fatal(err)
	}
	if user, inUse := s.ConnectionUser("connector:drive:work"); !inUse || user != "alpha" {
		t.Fatalf("ConnectionUser = %q, %v, want alpha, true", user, inUse)
	}
	if _, inUse := s.ConnectionUser("connector:drive:other"); inUse {
		t.Fatal("an unbound connection must not report a user")
	}
}
