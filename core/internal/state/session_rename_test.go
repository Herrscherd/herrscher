package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/statesavestest"
)

func TestARenameThatIsNotSavedLeavesTheSessionUnderItsName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	st.Sessions = []Session{{Name: "keep"}}
	st.Schedules = []schedule.Schedule{{Name: "nightly", Session: "keep"}}
	told := 0
	st.OnSessionRenamed(func(string, string) { told++ })
	statesavestest.Block(t, path)
	if err := st.RenameSession("keep", "moved"); err == nil {
		t.Fatal("a rename that could not be saved reported success")
	}
	if _, found := st.FindSession("keep"); !found || st.Schedules[0].Session != "keep" || told != 0 {
		t.Fatalf("sessions = %+v, schedules = %+v, told %d time(s), want everything as before", st.Sessions, st.Schedules, told)
	}
	statesavestest.Unblock(t, path)
	if err := st.RenameSession("keep", "moved"); err != nil {
		t.Fatal(err)
	}
	if _, found := st.FindSession("moved"); !found || st.Schedules[0].Session != "moved" || told != 1 {
		t.Fatalf("sessions = %+v, schedules = %+v, told %d time(s), want the new name everywhere", st.Sessions, st.Schedules, told)
	}
}
