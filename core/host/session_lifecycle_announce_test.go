package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAStewardsSessionLifecycleLeavesAreAnnouncedUnderTheirCaller(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	calls := map[string][]string{
		"close":     {"session", "close", "--name", "worker"},
		"archive":   {"session", "archive", "--name", "worker"},
		"resume":    {"session", "resume", "--name", "worker"},
		"switch":    {"session", "switch", "--name", "worker", "--vendor", backendfixture.Kind, "--cmd", "ls"},
		"interrupt": {"session", "interrupt", "--name", "worker"},
		"compact":   {"session", "compact", "--name", "worker"},
		"shell":     {"session", "shell", "--name", "worker", "--cmd", "ls"},
		"move":      {"session", "move", "--name", "worker"},
		"end":       {"session", "end", "--name", "worker"},
	}
	for verb, call := range calls {
		admitted, err := h.door.authorize(ctx, call)
		if err != nil {
			t.Errorf("session %s: the steward was refused through the hub: %v", verb, err)
			continue
		}
		if admitted.Session != "lead" {
			t.Errorf("session %s: admitted as %+v, want a run announced to the caller lead", verb, admitted)
		}
	}
}

func TestAnAgentIsRefusedACloseOfAnotherSessionOutsideItsSubtree(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	h := authzHubOver(t, st, reg)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"session", "close", "--name", "release"}); err == nil {
		t.Fatal("an agent closed a session outside its subtree through the hub")
	}
}

func TestTheManagedSessionLeavesDeclareTheResourceOfSessionCreate(t *testing.T) {
	reg := productionRegistry(t)
	create := mountedAccess(reg, "session", "create")
	if create == nil {
		t.Fatal("session create declares no access")
	}
	for _, leaf := range []string{"close", "archive", "resume", "switch"} {
		declared := mountedAccess(reg, "session", leaf)
		if declared == nil || declared.Resource != create.Resource {
			t.Errorf("session %s declares %+v, want the resource of session create", leaf, declared)
		}
	}
}
