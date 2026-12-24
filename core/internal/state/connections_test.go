package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func newConnectionState(t *testing.T) *State {
	t.Helper()
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddPerson(organisation.Person{ID: authz.LocalPersonID, Name: authz.LocalPersonID, Identities: []string{authz.LocalPersonID}}); err != nil {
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
	ids := computed("banyan:max-1", "banyan:max-2")
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", ids); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("banyan:max-2", "banyan", ids); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", liveSet("banyan:max-1", "banyan:max-2")); got != "banyan:max-2" {
		t.Fatalf("default = %q, want banyan:max-2 after the default moved", got)
	}
}

func TestADefaultBelongsToItsOwner(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:sam", "banyan", "sam", true, computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	live := liveSet("banyan:max-1", "banyan:sam")
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", live); got != "banyan:max-1" {
		t.Fatalf("local default = %q, want banyan:max-1: another owner's default must not replace it", got)
	}
	if got := s.DefaultConnection("sam", "banyan", live); got != "banyan:sam" {
		t.Fatalf("sam's default = %q, want banyan:sam", got)
	}
}

func TestSetDefaultRefusesAConnectionNoStoreHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("banyan:gone", "banyan", computed("banyan:max-1")); !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("a default on an unknown connection must be refused, got %v", err)
	}
}

func TestDefaultIgnoresMarksOfConnectionsThatNoLongerExist(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", liveSet()); got != "" {
		t.Fatalf("default = %q, want none once the account is gone", got)
	}
}

func TestAWriteDropsMarksOfConnectionsThatNoLongerExist(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("banyan:old", "banyan", computed("banyan:old")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("banyan:new", "banyan", computed("banyan:new")); err != nil {
		t.Fatal(err)
	}
	marks := s.SnapshotConnectionMarks()
	if len(marks) != 1 || marks[0].ID != "banyan:new" {
		t.Fatalf("marks = %+v, want only banyan:new after the next write", marks)
	}
}

func TestAResolutionOfAnotherConnectionKeepsAConnectorMark(t *testing.T) {
	s := newConnectionState(t)
	withConnector := liveSet("forgeConn:perso", "banyan:max-1")
	if err := s.SetDefaultConnection("forgeConn:perso", "testforge", computed("forgeConn:perso", "banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchConnection("banyan:max-1", "banyan", liveSet("banyan:max-1"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(authz.LocalPersonID, "testforge", withConnector); got != "forgeConn:perso" {
		t.Fatalf("default forgeConn = %q after a banyan resolution, want forgeConn:perso kept", got)
	}
}

func TestTouchWritesAtMostOncePerMinute(t *testing.T) {
	s := newConnectionState(t)
	live := liveSet("banyan:max-1")
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	if err := s.TouchConnection("banyan:max-1", "banyan", live, start); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchConnection("banyan:max-1", "banyan", live, start.Add(59*time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := s.SnapshotConnectionMarks()[0].LastUsed; !got.Equal(start) {
		t.Fatalf("lastUsed = %v, want %v: a touch within the minute must not move it", got, start)
	}
	if err := s.TouchConnection("banyan:max-1", "banyan", live, start.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := s.SnapshotConnectionMarks()[0].LastUsed; !got.Equal(start.Add(time.Minute)) {
		t.Fatalf("lastUsed = %v, want it moved after a full minute", got)
	}
}

func TestTouchRefusesAConnectionNoStoreHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.TouchConnection("banyan:gone", "banyan", liveSet(), time.Now()); !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("a touch on an unknown connection must be refused, got %v", err)
	}
}

func TestAddDeclaredRefusesAnIdentifierAlreadyListed(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("banyan:max-1", "banyan", authz.LocalPersonID, false, computed("banyan:max-1")); !errors.Is(err, connection.ErrExists) {
		t.Fatalf("add over a computed connection gave %v, want ErrConnectionExists", err)
	}
	if err := s.AddDeclaredConnection("banyan:work", "banyan", authz.LocalPersonID, false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:work", "banyan", authz.LocalPersonID, false, computed("banyan:max-1")); !errors.Is(err, connection.ErrExists) {
		t.Fatalf("add over a declared connection gave %v, want ErrConnectionExists", err)
	}
}

func TestAddDeclaredWithDefaultDropsTheDefaultItReplaces(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("banyan:a", "banyan", authz.LocalPersonID, true, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDeclaredConnection("banyan:b", "banyan", authz.LocalPersonID, true, computed()); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", liveSet("banyan:a", "banyan:b")); got != "banyan:b" {
		t.Fatalf("default = %q, want banyan:b: a new default must drop the one it replaces", got)
	}
	for _, mark := range s.SnapshotConnectionMarks() {
		if mark.ID == "banyan:a" && mark.Default {
			t.Fatal("banyan:a keeps its default mark after banyan:b replaced it")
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
		return liveSet("banyan:old"), nil
	}
	if err := s.AddDeclaredConnection("banyan:new", "banyan", authz.LocalPersonID, false, watched); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefaultConnection("banyan:old", "banyan", watched); err != nil {
		t.Fatal(err)
	}
	if readOutsideLock {
		t.Fatal("the liveness of the computed connections was read outside the state lock, so a write could race with it")
	}
}

func TestAttachMakesTheConnectionTheDefaultOfItsOwner(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("banyan:sam", "banyan", "sam", true); err != nil {
		t.Fatal(err)
	}
	live := liveSet("banyan:sam")
	if got := s.DefaultConnection("sam", "banyan", live); got != "banyan:sam" {
		t.Fatalf("sam's default = %q, want banyan:sam", got)
	}
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", live); got != "" {
		t.Fatalf("local default = %q, want none: an attached connection must not become the local default", got)
	}
}

func TestAttachWithoutDefaultKeepsTheCurrentDefault(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("banyan:max-2", "banyan", authz.LocalPersonID, false); err != nil {
		t.Fatal(err)
	}
	live := liveSet("banyan:max-1", "banyan:max-2")
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", live); got != "banyan:max-1" {
		t.Fatalf("default = %q, want banyan:max-1 kept: attaching without --default must not move it", got)
	}
	for _, mark := range s.SnapshotConnectionMarks() {
		if mark.ID == "banyan:max-2" && mark.Default {
			t.Fatal("banyan:max-2 became the default although it was attached without --default")
		}
	}
}

func TestAttachWithDefaultDropsTheDefaultItReplaces(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("banyan:max-2", "banyan", authz.LocalPersonID, true); err != nil {
		t.Fatal(err)
	}
	if got := s.DefaultConnection(authz.LocalPersonID, "banyan", liveSet("banyan:max-1", "banyan:max-2")); got != "banyan:max-2" {
		t.Fatalf("default = %q, want banyan:max-2 after an attach with --default", got)
	}
	for _, mark := range s.SnapshotConnectionMarks() {
		if mark.ID == "banyan:max-1" && mark.Default {
			t.Fatal("banyan:max-1 keeps its default mark after banyan:max-2 was attached as the default")
		}
	}
}

func TestAttachRefusesAnOwnerNoPersonHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AttachConnection("banyan:work", "banyan", "nobody", false); !errors.Is(err, organisation.ErrPersonUnknown) {
		t.Fatalf("attach for an unknown owner gave %v, want organisation.ErrPersonUnknown", err)
	}
}

func TestAddDeclaredRefusesAnOwnerNoPersonHolds(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("banyan:work", "banyan", "nobody", false, computed()); !errors.Is(err, organisation.ErrPersonUnknown) {
		t.Fatalf("add for an unknown owner gave %v, want organisation.ErrPersonUnknown", err)
	}
}

func TestRemoveDeclaredIsRefusedWhileASessionUsesIt(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("banyan:work", "banyan", authz.LocalPersonID, true, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSessionInSlot(Session{Name: "alpha", Vendor: "banyan", Connection: "banyan:work"}, nil); err != nil {
		t.Fatal(err)
	}
	err := s.RemoveDeclaredConnection("banyan:work")
	if !errors.Is(err, connection.ErrInUse) {
		t.Fatalf("remove gave %v, want ErrConnectionInUse", err)
	}
	inUse, ok := errors.AsType[*connection.InUseError](err)
	if !ok || inUse.Session != "alpha" {
		t.Fatalf("remove gave %v, want the refusal naming session alpha", err)
	}
	if len(s.SnapshotConnectionMarks()) != 1 {
		t.Fatal("a refused remove must keep the declared connection and its marks")
	}
}

func TestRemoveDeclaredDropsItsMarks(t *testing.T) {
	s := newConnectionState(t)
	if err := s.AddDeclaredConnection("banyan:work", "banyan", authz.LocalPersonID, true, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDeclaredConnection("banyan:work"); err != nil {
		t.Fatal(err)
	}
	if marks := s.SnapshotConnectionMarks(); len(marks) != 0 {
		t.Fatalf("marks = %+v, want none after the remove", marks)
	}
}

func TestRemoveDeclaredRefusesAConnectionNotDeclared(t *testing.T) {
	s := newConnectionState(t)
	if err := s.SetDefaultConnection("banyan:max-1", "banyan", computed("banyan:max-1")); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveDeclaredConnection("banyan:max-1"); !errors.Is(err, connection.ErrUnknown) {
		t.Fatalf("remove of a computed connection gave %v, want ErrConnectionUnknown", err)
	}
}

func TestAttachRefusesAConnectionADeclaredOneHolds(t *testing.T) {
	s := newConnectionState(t)
	addSam(t, s)
	if err := s.AddDeclaredConnection("drive:box", "drive", "sam", true, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachConnection("drive:box", "drive", authz.LocalPersonID, false); !errors.Is(err, connection.ErrExists) {
		t.Fatalf("attach over a declared connection gave %v, want ErrConnectionExists", err)
	}
	mark := s.SnapshotConnectionMarks()[0]
	if mark.Owner != "sam" || !mark.Default || !mark.Declared {
		t.Fatalf("mark = %+v, want the declared owner sam and its default untouched", mark)
	}
}

func addSam(t *testing.T, s *State) {
	t.Helper()
	if err := s.AddPerson(organisation.Person{ID: "sam", Name: "sam", Identities: []string{"sam"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckNewConnectionRefusesWhatAttachWouldRefuse(t *testing.T) {
	s := newConnectionState(t)
	addSam(t, s)
	if err := s.AddDeclaredConnection("drive:box", "drive", "sam", false, computed()); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckNewConnection("drive:box", authz.LocalPersonID); !errors.Is(err, connection.ErrExists) {
		t.Fatalf("check over a declared connection gave %v, want ErrConnectionExists", err)
	}
	if err := s.CheckNewConnection("drive:pd", "nobody"); !errors.Is(err, organisation.ErrPersonUnknown) {
		t.Fatalf("check for an unknown owner gave %v, want organisation.ErrPersonUnknown", err)
	}
	if err := s.CheckNewConnection("drive:pd", authz.LocalPersonID); err != nil {
		t.Fatalf("check for a free identifier gave %v, want nil", err)
	}
}
