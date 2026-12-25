package state

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func TestConcurrentAdmissionsNeverExceedTheHostCap(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	const limit, racers = 1, 40
	var wg sync.WaitGroup
	var mu sync.Mutex
	admitted := 0
	for range racers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.ReserveHostSlot("build1", limit); err != nil {
				if !errors.Is(err, fleet.ErrFull) {
					t.Error(err)
				}
				return
			}
			mu.Lock()
			admitted++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if admitted != limit {
		t.Fatalf("a cap of %d must admit exactly %d concurrent creates, admitted %d", limit, limit, admitted)
	}
}

func TestAHeldSlotCountsUntilItIsConvertedOrReleased(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	slot, err := st.ReserveHostSlot("build1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, again := st.ReserveHostSlot("build1", 1); !errors.Is(again, fleet.ErrFull) {
		t.Fatalf("a held slot must count against the cap, got %v", err)
	}
	slot.Release()
	slot.Release()
	again, err := st.ReserveHostSlot("build1", 1)
	if err != nil {
		t.Fatalf("a released slot must give its place back, got %v", err)
	}
	if err := st.AddSessionInSlot(Session{Name: "run-a", Host: "build1"}, again); err != nil {
		t.Fatal(err)
	}
	if got := st.SessionsOn("build1"); got != 1 {
		t.Fatalf("the converted slot must now be the session, counted once, got %d", got)
	}
	if _, err := st.ReserveHostSlot("build1", 1); !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("the recorded session must keep its place, got %v", err)
	}
	again.Release()
	if got := st.SessionsOn("build1"); got != 1 {
		t.Fatalf("releasing a converted slot must not free the session's place, got %d", got)
	}
}

func TestAFailedRecordGivesTheSlotBack(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	if err := st.AddSessionInSlot(Session{Name: "run-a", Host: "build1"}, nil); err != nil {
		t.Fatal(err)
	}
	slot, err := st.ReserveHostSlot("build1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(Session{Name: "run-a", Host: "build1"}, slot); err == nil {
		t.Fatal("a duplicate session name must be refused")
	}
	if _, err := st.ReserveHostSlot("build1", 2); err != nil {
		t.Fatalf("a refused record must not keep a place, got %v", err)
	}
}

func TestUpdateHostKeepsWritesMadeSinceTheRead(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv"}); err != nil {
		t.Fatal(err)
	}
	stale, _ := st.FindHost("build1")
	if _, err := st.UpdateHost("build1", func(h *fleet.Host) error {
		h.Projects, h.AllProjects = []string{"api"}, false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateHost("build1", func(h *fleet.Host) error {
		h.Bin, h.Version = "/home/me/.herrscher/bin/herrscher", "v1"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if len(got.Projects) != 1 || got.Projects[0] != "api" || got.Bin == "" || got.Version != "v1" {
		t.Fatalf("two commands writing different fields must both survive, got %+v", got)
	}
	if stale.Projects != nil {
		t.Fatal("a copy read earlier must not change under the caller")
	}
}

func TestUpdateHostRefusesAnUnknownHostAndAFailedChange(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	if _, err := st.UpdateHost("ghost", func(*fleet.Host) error { return nil }); !errors.Is(err, fleet.ErrUnknown) {
		t.Fatalf("an unknown host must be refused, got %v", err)
	}
	if err := st.AddHost(fleet.Host{Name: "build1"}); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("refused by the change")
	if _, err := st.UpdateHost("build1", func(h *fleet.Host) error {
		h.MaxSessions = 9
		return failure
	}); !errors.Is(err, failure) {
		t.Fatalf("the change's error must come back, got %v", err)
	}
	if got, _ := st.FindHost("build1"); got.MaxSessions != 0 {
		t.Fatalf("a refused change must not be stored, got %d", got.MaxSessions)
	}
}

func TestAddHostRefusesAnExistingName(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: "me@one"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: "me@two"}); !errors.Is(err, fleet.ErrExists) {
		t.Fatalf("a second add of the same name must be refused, got %v", err)
	}
	if got, _ := st.FindHost("build1"); got.SSH != "me@one" {
		t.Fatalf("the first record must stand, got %q", got.SSH)
	}
}

func TestResumeSessionInSlotConvertsThePlaceIntoTheSession(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(Session{Name: "parked", Host: "build1", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	slot, err := st.ReserveHostSlot("build1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ResumeSessionInSlot("parked", slot); err != nil {
		t.Fatal(err)
	}
	if got := st.SessionsOn("build1"); got != 1 {
		t.Fatalf("the resumed session holds its place once, got %d", got)
	}
	if _, err := st.ReserveHostSlot("build1", 1); !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("the place must now count as the session's, not as free, got %v", err)
	}
}

func TestResumeGivesBackTheResumedPlace(t *testing.T) {
	st := NewState(t.TempDir() + "/state.json")
	if err := st.AddSessionInSlot(Session{Name: "parked", Host: "build1", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	slot, err := st.ReserveHostSlot("build1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ResumeSessionInSlot("parked", slot); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ReserveHostSlot("build1", 2); err != nil {
		t.Fatalf("a resumed session holds one place and the slot it took must be given back, got %v", err)
	}
}
