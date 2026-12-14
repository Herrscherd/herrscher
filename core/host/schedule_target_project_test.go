package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func scheduleWithArgs(st *state.State, principal authz.Principal, args map[string]string) error {
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, principal)
	_, err := addSchedule(ctx, clitext.NewMessages(), i18n.English, st, singleAgent{name: "known"}, contracts.Input{Args: args}, time.Now())
	return err
}

func storedSchedule(st *state.State, name string) bool {
	schedules := st.SnapshotSchedules()
	for idx := range schedules {
		if schedules[idx].Name == name {
			return true
		}
	}
	return false
}

func TestAnAgentScheduleNamingAnUnknownProjectIsRefused(t *testing.T) {
	st := governedMemoryState(t)
	args := map[string]string{paramName: "nightly", paramAgent: "known", "project": "ghost", "task": "build", "every": "1h"}
	if err := scheduleWithArgs(st, authz.Principal{ID: "chat:1"}, args); err == nil {
		t.Fatal("a schedule naming an unknown project was created")
	}
	if storedSchedule(st, "nightly") {
		t.Fatal("the refused schedule was stored")
	}
}

func TestAReadOnlyMemberCannotScheduleAnAgentInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	args := map[string]string{paramName: "nightly", paramAgent: "known", "project": "shop", "task": "build", "every": "1h"}
	if err := scheduleWithArgs(st, authz.Principal{ID: "chat:2"}, args); err == nil {
		t.Fatal("a lire member scheduled an agent in a governed project")
	}
	if storedSchedule(st, "nightly") {
		t.Fatal("the refused schedule was stored")
	}
}
