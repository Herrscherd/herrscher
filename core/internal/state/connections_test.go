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

func computed(ids ...string) func() (map[string]bool, error) {
	return func() (map[string]bool, error) {
		return liveSet(ids...), nil
	}
}

func TestSetDefaultMarksOneConnectionPerType(t *testing.T) {
	s := newConnectionState(t)
	ids := computed("claude:max-1", "claude:max-2")
	if err := s.SetDefaultConnection("claude:max-1", "claude", ids); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:max-2", "claude", ids); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(LocalPersonID, "claude", liveSet("claude:max-1", "claude:max-2")); got != "claude:max-2" {
		t.Fatalf("default = %q, want claude:max-2 after the default moved", got)
	}
}

func TestADefaultBelongsToItsOwner(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:max-1", "claude", computed("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("claude:sam", "claude", "sam", true, computed("claude:max-1")); err != nil {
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
	if err := s.SetDefaultConnection("claude:gone", "claude", computed("claude:max-1")); !errors.Is(err, ErrConnectionUnknown) {
		t.Fatalf("a default on an unknown connection must be refused, got %v", err)
	}
}

func TestDefaultIgnoresMarksOfConnectionsThatNoLongerExist(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:max-1", "claude", computed("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(LocalPersonID, "claude", liveSet()); got != "" {
		t.Fatalf("default = %q, want none once the account is gone", got)
	}
}

func TestAWriteDropsMarksOfConnectionsThatNoLongerExist(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:old", "claude", computed("claude:old")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:new", "claude", computed("claude:new")); err != nil {
		t.Fatal(err)
	}
	marks := s.SnapshotConnectionMarks()
	if len(marks) != 1 || marks[0].ID != "claude:new" {
		t.Fatalf("marks = %+v, want only claude:new after the next write", marks)
	}
}

func TestAResolutionOfAnotherConnectionKeepsAConnectorMark(t *testing.T) {
	s := newConnectionState(t)
	withConnector := liveSet("forgeConn:perso", "claude:max-1")
	if err := s.SetDefaultConnection("forgeConn:perso", "testforge", computed("forgeConn:perso", "claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchConnection("claude:max-1", "claude", liveSet("claude:max-1"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(LocalPersonID, "testforge", withConnector); got != "forgeConn:perso" {
		t.Fatalf("default forgeConn = %q after a claude resolution, want forgeConn:perso kept", got)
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
	if err := s.AddDeclaredConnection("claude:max-1", "claude", LocalPersonID, false, computed("claude:max-1")); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("add over a computed connection gave %v, want ErrConnectionExists", err)
	}
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, false, computed("claude:max-1")); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("add over a declared connection gave %v, want ErrConnectionExists", err)
	}
}

func TestAddDeclaredWithDefaultDropsTheDefaultItReplaces(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("claude:a", "claude", LocalPersonID, true, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("claude:b", "claude", LocalPersonID, true, computed()); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(LocalPersonID, "claude", liveSet("claude:a", "claude:b")); got != "claude:b" {
		t.Fatalf("default = %q, want claude:b: a new default must drop the one it replaces", got)
	}
	for _, mark := range s.SnapshotConnectionMarks() {
		if mark.ID == "claude:a" && mark.Default {
			t.Fatal("claude:a keeps its default mark after claude:b replaced it")
		}
	}
}

func TestLivenessIsReadUnderTheStateLock(t *testing.T) {
	s := newConnectionState(t)
	var readOutsideLock bool
	watched := func() (map[string]bool, error) {
		if s.mu.TryLock() {
			s.mu.Unlock()
			readOutsideLock = true
		}
		return liveSet("claude:old"), nil
	}
	if err := s.AddDeclaredConnection("claude:new", "claude", LocalPersonID, false, watched); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("claude:old", "claude", watched); err != nil {
		t.Fatal(err)
	}
	if readOutsideLock {
		t.Fatal("the liveness of the computed connections was read outside the state lock, so a write could race with it")
	}
}

func TestAttachMakesTheConnectionTheDefaultOfItsOwner(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("claude:sam", "claude", "sam", true); err != nil {
		t.Fatal(err)
	}
	live := liveSet("claude:sam")
	if got := s.DefaultConnection("sam", "claude", live); got != "claude:sam" {
		t.Fatalf("sam's default = %q, want claude:sam", got)
	}
	if got := s.DefaultConnection(LocalPersonID, "claude", live); got != "" {
		t.Fatalf("local default = %q, want none: an attached connection must not become the local default", got)
	}
}

func TestAttachWithoutDefaultKeepsTheCurrentDefault(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:max-1", "claude", computed("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("claude:max-2", "claude", LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	live := liveSet("claude:max-1", "claude:max-2")
	if got := s.DefaultConnection(LocalPersonID, "claude", live); got != "claude:max-1" {
		t.Fatalf("default = %q, want claude:max-1 kept: attaching without --default must not move it", got)
	}
	for _, mark := range s.SnapshotConnectionMarks() {
		if mark.ID == "claude:max-2" && mark.Default {
			t.Fatal("claude:max-2 became the default although it was attached without --default")
		}
	}
}

func TestAttachWithDefaultDropsTheDefaultItReplaces(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("claude:max-1", "claude", computed("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("claude:max-2", "claude", LocalPersonID, true); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(LocalPersonID, "claude", liveSet("claude:max-1", "claude:max-2")); got != "claude:max-2" {
		t.Fatalf("default = %q, want claude:max-2 after an attach with --default", got)
	}
	for _, mark := range s.SnapshotConnectionMarks() {
		if mark.ID == "claude:max-1" && mark.Default {
			t.Fatal("claude:max-1 keeps its default mark after claude:max-2 was attached as the default")
		}
	}
}

func TestAttachRefusesAnOwnerNoPersonHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AttachConnection("claude:work", "claude", "nobody", false); !errors.Is(err, ErrUnknownPerson) {
		t.Fatalf("attach for an unknown owner gave %v, want ErrUnknownPerson", err)
	}
}

func TestAddDeclaredRefusesAnOwnerNoPersonHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("claude:work", "claude", "nobody", false, computed()); !errors.Is(err, ErrUnknownPerson) {
		t.Fatalf("add for an unknown owner gave %v, want ErrUnknownPerson", err)
	}
}

func TestRemoveDeclaredIsRefusedWhileASessionUsesIt(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, true, computed()); err != nil {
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
	if err := s.AddDeclaredConnection("claude:work", "claude", LocalPersonID, true, computed()); err != nil {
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
	if err := s.SetDefaultConnection("claude:max-1", "claude", computed("claude:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDeclaredConnection("claude:max-1"); !errors.Is(err, ErrConnectionUnknown) {
		t.Fatalf("remove of a computed connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestAttachRefusesAConnectionADeclaredOneHolds(t *testing.T) {
	s := newConnectionState(t)
	addSam(t, s)
	if err := s.AddDeclaredConnection("drive:box", "drive", "sam", true, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("drive:box", "drive", LocalPersonID, false); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("attach over a declared connection gave %v, want ErrConnectionExists", err)
	}
	mark := s.SnapshotConnectionMarks()[0]
	if mark.Owner != "sam" || !mark.Default || !mark.Declared {
		t.Fatalf("mark = %+v, want the declared owner sam and its default untouched", mark)
	}
}

func addSam(t *testing.T, s *State) {
	t.Helper()
	if err := s.AddPerson(Person{ID: "sam", Name: "sam", Identities: []string{"sam"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckNewConnectionRefusesWhatAttachWouldRefuse(t *testing.T) {
	s := newConnectionState(t)
	addSam(t, s)
	if err := s.AddDeclaredConnection("drive:box", "drive", "sam", false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckNewConnection("drive:box", LocalPersonID); !errors.Is(err, ErrConnectionExists) {
		t.Fatalf("check over a declared connection gave %v, want ErrConnectionExists", err)
	}
	if err := s.CheckNewConnection("drive:pd", "nobody"); !errors.Is(err, ErrUnknownPerson) {
		t.Fatalf("check for an unknown owner gave %v, want ErrUnknownPerson", err)
	}
	if err := s.CheckNewConnection("drive:pd", LocalPersonID); err != nil {
		t.Fatalf("check for a free identifier gave %v, want nil", err)
	}
}
