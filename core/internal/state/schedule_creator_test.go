package state

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func TestAScheduleWhoseCreatorLostTheWriteRightDoesNotFire(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", projects.RoleWrite, authz.PersonActor("alice"), orgNow()))
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h", CreatedBy: "bob"}))
	must(t, st.SetProjectMemberRole("herrscher", "bob", projects.RoleRead, authz.PersonActor("alice"), orgNow()))
	sched := st.SnapshotSchedules()[0]
	if err := st.RequireScheduleCreator(sched); !errors.Is(err, projects.ErrRole) {
		t.Fatalf("a schedule of a demoted creator may fire: err = %v, want ErrRole", err)
	}
}

func TestAScheduleOfAStillWritingCreatorFires(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h", CreatedBy: "alice"}))
	if err := st.RequireScheduleCreator(st.SnapshotSchedules()[0]); err != nil {
		t.Fatalf("an admin's schedule was refused: %v", err)
	}
}

func TestTheLocalPersonsScheduleAlwaysFires(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h", CreatedBy: authz.LocalPersonID}))
	if err := st.RequireScheduleCreator(st.SnapshotSchedules()[0]); err != nil {
		t.Fatalf("the local person's schedule was refused: %v", err)
	}
}

func TestAGovernedScheduleWithoutACreatorDoesNotFire(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h"}))
	if err := st.RequireScheduleCreator(st.SnapshotSchedules()[0]); err == nil {
		t.Fatal("an unattributed schedule of a governed project may fire")
	}
}

func TestAScheduleOfAnOpenProjectFiresWithoutACreator(t *testing.T) {
	st := newOrgState(t)
	must(t, st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}))
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "open", Task: "build", Every: "1h", CreatedAt: time.Now().UTC().Format(time.RFC3339)}))
	if err := st.RequireScheduleCreator(st.SnapshotSchedules()[0]); err != nil {
		t.Fatalf("an open project's schedule was refused: %v", err)
	}
}

func TestAScheduleFiringIntoAGovernedSessionChecksItsProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProject(projects.Project{Name: "open", Repos: []string{"open"}}))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "herrscher", Repo: "herrscher", Person: "alice"}, nil))
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "open", Session: "lead", Task: "build", Every: "1h", CreatedBy: "bob"}))
	if err := st.RequireScheduleCreator(st.SnapshotSchedules()[0]); err == nil {
		t.Fatal("a schedule of an outsider fired into a session of a governed project it does not write")
	}
}

func TestAScheduleNamingAnUnknownProjectDoesNotFire(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "ghost", Task: "build", Every: "1h", CreatedBy: "alice"}))
	if err := st.RequireScheduleCreator(st.SnapshotSchedules()[0]); err == nil {
		t.Fatal("a schedule naming an unknown project fired")
	}
}
