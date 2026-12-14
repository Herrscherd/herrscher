package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func TestAnOldScheduleOfAGovernedProjectIsAttributedToTheLocalPerson(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	seeded, err := LoadState(path)
	must(t, err)
	must(t, seeded.AddPerson(Person{ID: "alice", Name: "alice"}))
	must(t, seeded.AddProject(Project{Name: "herrscher", Repos: []string{"herrscher"}}))
	must(t, seeded.AddProjectMember("herrscher", "alice", ProjectRoleAdmin, PersonActor("alice"), orgNow()))
	must(t, seeded.PutSchedule(schedule.Schedule{Name: "legacy", Project: "herrscher", Task: "build", Every: "1h"}))

	back, err := LoadState(path)
	must(t, err)
	sched := back.SnapshotSchedules()[0]
	if sched.CreatedBy != LocalPersonID {
		t.Fatalf("an old schedule carries creator %q, want the local person", sched.CreatedBy)
	}
	if err = back.RequireScheduleCreator(sched); err != nil {
		t.Fatalf("an old schedule of a governed project stops firing: %v", err)
	}

	again, err := LoadState(path)
	must(t, err)
	if got := again.SnapshotSchedules()[0].CreatedBy; got != LocalPersonID {
		t.Fatalf("the migration is not idempotent: creator %q on the second load", got)
	}
}
