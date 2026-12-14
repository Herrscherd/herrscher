package host

import (
	"context"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func scheduleAs(st *state.State, principal authz.Principal) error {
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	input := contracts.Input{Args: map[string]string{paramName: "nightly", paramSession: "lead", "task": "build", "every": "1h"}}
	_, err := addSchedule(ctx, clitext.NewMessages(), i18n.English, st, nil, input, time.Now())
	return err
}

func TestAReadOnlyMemberCannotScheduleInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := scheduleAs(st, authz.Principal{ID: "chat:2"})
	if !errors.Is(err, errProjectRoleTooLow) {
		t.Fatalf("a lire member schedules: err = %v, want errProjectRoleTooLow", err)
	}
	for _, sched := range st.SnapshotSchedules() {
		if sched.Name == "nightly" {
			t.Fatal("the refused schedule must not be stored")
		}
	}
}

func TestAWriterSchedulesCarryTheProjectIdentifier(t *testing.T) {
	st := governedMemoryState(t)
	if err := st.SetProjectMemberRole("shop", "lea", state.ProjectRoleWrite, "sam", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := scheduleAs(st, authz.Principal{ID: "chat:2"}); err != nil {
		t.Fatalf("an ecrire member schedules: %v", err)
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
