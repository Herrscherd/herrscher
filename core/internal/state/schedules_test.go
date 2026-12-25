package state

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func TestSchedulesSurviveARoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	sc := schedule.Schedule{Name: "digest", Agent: "scout", Every: "24h", Task: "read the PRs", CreatedAt: "2026-08-25T09:00:00Z"}
	if err := s.PutSchedule(sc); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	got := back.SnapshotSchedules()
	if len(got) != 1 || got[0].Name != "digest" || got[0].Task != "read the PRs" {
		t.Fatalf("SnapshotSchedules = %+v, want the one written", got)
	}
}

func TestPutScheduleUpsertsByName(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.PutSchedule(schedule.Schedule{Name: "digest", Task: "old"}); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	if err := s.PutSchedule(schedule.Schedule{Name: "digest", Task: "new"}); err != nil {
		t.Fatalf("PutSchedule again: %v", err)
	}
	got := s.SnapshotSchedules()
	if len(got) != 1 || got[0].Task != "new" {
		t.Fatalf("SnapshotSchedules = %+v, want one row carrying the new task", got)
	}
}

func TestScheduleMutatorsReportAnUnknownName(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if ok, err := s.RemoveSchedule("nope", authz.PersonActor(authz.LocalPersonID)); ok || err != nil {
		t.Errorf("RemoveSchedule(unknown) = %v, %v, want false, nil", ok, err)
	}
	if ok, err := s.SetSchedulePaused("nope", true, authz.PersonActor(authz.LocalPersonID)); ok || err != nil {
		t.Errorf("SetSchedulePaused(unknown) = %v, %v, want false, nil", ok, err)
	}
	if err := s.StampScheduleRun("nope", "2026-08-25T09:00:00Z"); err != nil {
		t.Errorf("StampScheduleRun(unknown) = %v, want nil", err)
	}
}

func TestSchedulePauseAndStampPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	if err := s.PutSchedule(schedule.Schedule{Name: "digest", Task: "t", CreatedAt: "2026-08-25T09:00:00Z"}); err != nil {
		t.Fatalf("PutSchedule: %v", err)
	}
	if ok, err := s.SetSchedulePaused("digest", true, authz.PersonActor(authz.LocalPersonID)); !ok || err != nil {
		t.Fatalf("SetSchedulePaused = %v, %v", ok, err)
	}
	if err := s.StampScheduleRun("digest", "2026-08-25T10:00:00Z"); err != nil {
		t.Fatalf("StampScheduleRun: %v", err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	got := back.SnapshotSchedules()
	if len(got) != 1 || !got[0].Paused || got[0].LastRun != "2026-08-25T10:00:00Z" {
		t.Fatalf("SnapshotSchedules = %+v, want it paused and stamped", got)
	}
	if ok, err := back.RemoveSchedule("digest", authz.PersonActor(authz.LocalPersonID)); !ok || err != nil {
		t.Fatalf("RemoveSchedule = %v, %v", ok, err)
	}
	if got := back.SnapshotSchedules(); len(got) != 0 {
		t.Fatalf("SnapshotSchedules = %+v, want nothing left", got)
	}
}

func TestAStateFileWithoutSchedulesLoadsNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte(`{"home":{},"sessions":[]}`), 0o600); err != nil {
		t.Fatalf("seed state.json: %v", err)
	}
	s, err := LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if got := s.SnapshotSchedules(); len(got) != 0 {
		t.Fatalf("SnapshotSchedules = %+v, want none", got)
	}
}

func TestAScheduleReachingTwoProjectsIsManagedByWritersOfBoth(t *testing.T) {
	st := newElementState(t)
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"shop"}}))
	must(t, st.AddProjectMember("shop", "alice", projects.RoleAdmin, authz.PersonActor("alice"), orgNow()))
	must(t, st.AddSessionInSlot(Session{Name: "elsewhere", Project: "shop", Repo: "shop"}, nil))
	st.Schedules = append(st.Schedules, schedule.Schedule{Name: "both", Task: "t", Project: "herrscher", Session: "elsewhere"})
	if _, err := st.SetSchedulePaused("both", true, authz.PersonActor("bob")); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("a writer of one project paused a schedule reaching the other: err = %v, want ErrNotMember", err)
	}
	if _, err := st.RemoveSchedule("both", authz.PersonActor("bob")); !errors.Is(err, projects.ErrNotMember) {
		t.Fatalf("a writer of one project removed a schedule reaching the other: err = %v, want ErrNotMember", err)
	}
	if len(st.Schedules) != 1 {
		t.Fatal("a refused removal dropped the schedule")
	}
}

func TestAddScheduleRefusesAnExistingName(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddSchedule(schedule.Schedule{Name: "digest", Task: "old"}))
	if err := st.AddSchedule(schedule.Schedule{Name: "digest", Task: "new"}); !isScheduleExists(err) {
		t.Fatalf("err = %v, want a schedule.ExistsError", err)
	}
	if len(st.Schedules) != 1 || st.Schedules[0].Task != "old" {
		t.Fatalf("a refused add changed the schedules: %+v", st.Schedules)
	}
}

func TestConcurrentAddsOfOneNameKeepOneSchedule(t *testing.T) {
	st := newOrgState(t)
	var wg sync.WaitGroup
	var added atomic.Int32
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := st.AddSchedule(schedule.Schedule{Name: "digest", Task: "t"}); err == nil {
				added.Add(1)
			}
		}()
	}
	wg.Wait()
	if added.Load() != 1 {
		t.Fatalf("%d adds of one name succeeded, want 1", added.Load())
	}
	if len(st.SnapshotSchedules()) != 1 {
		t.Fatalf("schedules = %d, want 1", len(st.SnapshotSchedules()))
	}
}

func isScheduleExists(err error) bool {
	_, taken := errors.AsType[*schedule.ExistsError](err)
	return taken
}
