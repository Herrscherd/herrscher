package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAnAgentScheduleNamingAnUnknownProjectIsRefused(t *testing.T) {
	st := governedMemoryState(t)
	err := scheduleAs(t, st, "chat:1", "add", "--name", "nightly", "--agent", "scout", "--project", "ghost", "--task", "build", "--every", "1h")
	if missing, ok := errors.AsType[*NotFoundError](err); !ok || missing.Kind != kindProject || missing.Name != "ghost" {
		t.Fatalf("a schedule naming an unknown project: err = %v, want ghost not found", err)
	}
	if _, stored := storedNightly(st); stored {
		t.Fatal("the refused schedule was stored")
	}
}

func TestAReadOnlyMemberCannotScheduleAnAgentInAGovernedProject(t *testing.T) {
	st := governedMemoryState(t)
	err := scheduleAs(t, st, "chat:2", "add", "--name", "nightly", "--agent", "scout", "--project", "shop", "--task", "build", "--every", "1h")
	if !errors.Is(err, projects.ErrSessionRole) {
		t.Fatalf("a lire member schedules an agent: err = %v, want projects.ErrSessionRole", err)
	}
	if _, stored := storedNightly(st); stored {
		t.Fatal("the refused schedule was stored")
	}
}
