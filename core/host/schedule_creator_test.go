package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func withPrincipal(principal authz.Principal) context.Context {
	return authz.WithPrincipal(context.Background(), principal)
}

func nightlyBy(t *testing.T, st *state.State) {
	t.Helper()
	if err := addNightlyAs(t, st, "chat:1"); err != nil {
		t.Fatal(err)
	}
}

func TestAScheduleRecordsItsCreator(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st)
	if nightly, _ := scheduleStored(st, "nightly"); nightly.CreatedBy != "sam" {
		t.Fatalf("CreatedBy = %q, want sam", nightly.CreatedBy)
	}
}

func TestAReadOnlyMemberCannotRemoveASchedule(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st)
	err := scheduleAs(t, st, "chat:2", "rm", "--name", "nightly")
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member removed a schedule: err = %v, want errProjectRoleTooLow", err)
	}
	if _, still := scheduleStored(st, "nightly"); !still {
		t.Fatal("the refused removal deleted the schedule")
	}
}

func TestAReadOnlyMemberCannotPauseOrRunASchedule(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st)
	if err := scheduleAs(t, st, "chat:2", "pause", "--name", "nightly"); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member paused a schedule: err = %v, want errProjectRoleTooLow", err)
	}
	if err := scheduleAs(t, st, "chat:2", "run", "--name", "nightly"); !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member fired a schedule: err = %v, want errProjectRoleTooLow", err)
	}
}

func TestAWriterCanRemoveASchedule(t *testing.T) {
	st := governedMemoryState(t)
	nightlyBy(t, st)
	if err := st.SetProjectMemberRole("shop", "lea", projects.RoleWrite, authz.PersonActor("sam"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := scheduleAs(t, st, "chat:2", "rm", "--name", "nightly"); err != nil {
		t.Fatalf("an write member could not remove the schedule: %v", err)
	}
}

func englishLanguage() languageSource {
	return languageSource(func() i18n.Language { return i18n.English })
}
