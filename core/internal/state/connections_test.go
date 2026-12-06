package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func newConnectionState(t *testing.T) *State {
	t.Helper()
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddPerson(Person{ID: LocalPersonID, Name: LocalPersonID, Identities: []string{LocalPersonID}}); err != nil {
		t.Fatal(err)
	}
	return s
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
	if got := s.DefaultConnection(LocalPersonID, "claude", live); got != "claude:max-2" {
		t.Fatalf("default = %q, want claude:max-2 after the default moved", got)
	}
}

func TestADefaultBelongsToItsOwner(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:max-1", "claude", liveSet("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("claude:sam", "claude", "sam", true, liveSet("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	live := liveSet("claude:max-1", "claude:sam")
	if got := s.DefaultConnection(LocalPersonID, "claude", live); got != "claude:max-1" {
		t.Fatalf("local default = %q, want claude:max-1: another owner's default must not replace it", got)
	}
	if got := s.DefaultConnection("sam", "claude", live); got != "claude:sam" {
		t.Fatalf("sam's default = %q, want claude:sam", got)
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
	if got := s.DefaultConnection(LocalPersonID, "claude", liveSet()); got != "" {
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

func TestAResolutionOfAnotherConnectionKeepsAConnectorMark(t *testing.T) {
	s := newConnectionState(t)
	withConnector := liveSet("github:perso", "claude:max-1")
	if err := s.SetDefaultConnection("github:perso", "github", withConnector); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchConnection("claude:max-1", "claude", liveSet("claude:max-1"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(LocalPersonID, "github", withConnector); got != "github:perso" {
		t.Fatalf("default github = %q after a claude resolution, want github:perso kept", got)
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

func TestAddDeclaredRefusesAnIdentifierAlreadyListed(t *testing.T) {
	s := newConnectionState(t)
	live := liveSet("claude:max-1")
	if err := s.AddDeclaredConnection("claude:max-1", "claude", LocalPersonID, false, live); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("add over a computed connection gave %v, want ErrConnectionExists", err)
	}
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, false, live); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, false, liveSet("claude:max-1", "claude:work")); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("add over a declared connection gave %v, want ErrConnectionExists", err)
	}
}

func TestAddDeclaredRefusesAnOwnerNoPersonHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("claude:work", "claude", "nobody", false, liveSet()); !errors.Is(err, ErrUnknownPerson) {
		t.Fatalf("add for an unknown owner gave %v, want ErrUnknownPerson", err)
	}
}

func TestRemoveDeclaredIsRefusedWhileASessionUsesIt(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, true, liveSet()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSession(Session{Name: "alpha", Vendor: "claude", Connection: "claude:work"}); err != nil {
		t.Fatal(err)
	}
	err := s.RemoveDeclaredConnection("claude:work")
	if !errors.Is(err, ErrConnectionInUse) {
		t.Fatalf("remove gave %v, want ErrConnectionInUse", err)
	}
	inUse, ok := errors.AsType[*ConnectionInUseError](err)
	if !ok || inUse.Session != "alpha" {
		t.Fatalf("remove gave %v, want the refusal naming session alpha", err)
	}
	if len(s.SnapshotConnectionMarks()) != 1 {
		t.Fatal("a refused remove must keep the declared connection and its marks")
	}
}

func TestRemoveDeclaredDropsItsMarks(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, true, liveSet()); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDeclaredConnection("claude:work"); err != nil {
		t.Fatal(err)
	}
	if marks := s.SnapshotConnectionMarks(); len(marks) != 0 {
		t.Fatalf("marks = %+v, want none after the remove", marks)
	}
}

func TestRemoveDeclaredRefusesAConnectionNotDeclared(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:max-1", "claude", liveSet("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDeclaredConnection("claude:max-1"); !errors.Is(err, ErrConnectionUnknown) {
		t.Fatalf("remove of a computed connection gave %v, want ErrConnectionUnknown", err)
	}
}
