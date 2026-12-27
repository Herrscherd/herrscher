package host

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAReadOnlyMemberCannotScheduleInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := addNightlyAs(t, st, "chat:2")
	if !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire member schedules: err = %v, want projects.ErrSessionRole", err)
	}
	for _, sched := range st.SnapshotSchedules() {
		if sched.Name == "nightly" {
			t.Fatal("the refused schedule must not be stored")
		}
	}
}

func TestAWriterSchedulesCarryTheProjectIdentifier(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", projects.RoleWrite, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := addNightlyAs(t, st, "chat:2"); err != nil {
		t.Fatalf("an write member schedules: %v", err)
	}
	shop, _ := st.FindProject("shop")
	for _, sched := range st.SnapshotSchedules() {
		if sched.Name == "nightly" {
			if sched.ProjectID != shop.ID {
				t.Fatalf("the schedule carries %q, want %q", sched.ProjectID, shop.ID)
			}
			return
		}
	}
	t.Fatal("the schedule was not stored")
}

func TestAnUnlinkedDeviceSchedulesOnAnOpenProject(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := addNightlyAs(t, st, "chat:9"); err != nil {
		t.Fatalf("an unlinked device must schedule on an open project: %v", err)
	}
	for _, sched := range st.SnapshotSchedules() {
		if sched.Name == "nightly" {
			if sched.CreatedBy != "principal:chat:9" {
				t.Fatalf("the schedule must carry the device principal, got %q", sched.CreatedBy)
			}
			return
		}
	}
	t.Fatal("the schedule was not stored")
}

func TestAnUnlinkedDeviceCannotScheduleInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	if err := addNightlyAs(t, st, "chat:9"); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an unlinked device on a governed project: err = %v, want ErrCallerUnlinked", err)
	}
}

func TestAnEmptyPrincipalCannotScheduleEvenOnAnOpenProject(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "shop", Repo: "api"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := addNightlyAs(t, st, ""); !errors.Is(err, authz.ErrCallerUnlinked) {
		t.Fatalf("an empty principal must be refused: err = %v", err)
	}
}
