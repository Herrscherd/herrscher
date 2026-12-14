package state

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

func TestRemoveScheduleRefusesAPersonWithoutWriteOnTheProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()))
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h", CreatedBy: "alice"}))

	if _, err := st.RemoveSchedule("nightly", PersonActor("bob")); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("err = %v, want ErrProjectRole for a reader removing a schedule", err)
	}
	if len(st.SnapshotSchedules()) != 1 {
		t.Fatal("a refused removal dropped the schedule")
	}
}

func TestPauseScheduleRefusesAPersonWithoutWriteOnTheProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.AddProjectMember("herrscher", "bob", ProjectRoleRead, PersonActor("alice"), orgNow()))
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h", CreatedBy: "alice"}))

	if _, err := st.SetSchedulePaused("nightly", true, PersonActor("bob")); !errors.Is(err, ErrProjectRole) {
		t.Fatalf("err = %v, want ErrProjectRole for a reader pausing a schedule", err)
	}
	if st.SnapshotSchedules()[0].Paused {
		t.Fatal("a refused pause suspended the schedule")
	}
}

func TestTheLocalPersonManagesEveryScheduleWhateverTheProject(t *testing.T) {
	st := newGovernedProjectState(t)
	must(t, st.PutSchedule(schedule.Schedule{Name: "nightly", Project: "herrscher", Task: "build", Every: "1h", CreatedBy: "alice"}))

	if _, err := st.SetSchedulePaused("nightly", true, PersonActor(LocalPersonID)); err != nil {
		t.Fatalf("the local person was refused a pause: %v", err)
	}
	if ok, err := st.RemoveSchedule("nightly", PersonActor(LocalPersonID)); err != nil || !ok {
		t.Fatalf("RemoveSchedule = %v, %v, want the local person to remove it", ok, err)
	}
}
