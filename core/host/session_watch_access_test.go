package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionWatchDeclaresReadOnSessionAndAdmitsEveryRoleThatReadsIt(t *testing.T) {
	reg := operatorRegistryForTest(t)
	argv := []string{"session", "watch", "--name=alpha"}
	requireDeclaredLevel(t, reg, argv, contracts.LevelRead)
	for _, role := range []authz.Role{authz.RoleViewer, authz.RoleMember, authz.RoleAgent, authz.RoleOperator, authz.RoleOwner} {
		requireDecision(t, reg, argv, role, true)
	}
}

func TestSessionWatchRefusesASessionThatDoesNotReachTheWatchedSession(t *testing.T) {
	reg := operatorRegistryForTest(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	h := authzHubOver(t, st, reg)
	ctx := withSessionPrincipal(context.Background(), "revue")
	_, err := h.authorize(ctx, []string{"session", "watch", "--name=release"})
	if err == nil {
		t.Fatal("a session must not watch the events of a session it did not delegate")
	}
	if !strings.Contains(err.Error(), "release") {
		t.Fatalf("refusal %q must name the watched session", err)
	}
}
