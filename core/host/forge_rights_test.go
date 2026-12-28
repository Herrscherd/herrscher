package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestVerdictVerbsDeclareTheirLevelAndNoAgentReachesThem(t *testing.T) {
	reg := operatorRegistryForTest(t)
	requireDeclaredLevel(t, reg, []string{"session", "pr", "approve"}, contracts.LevelSend)
	requireDeclaredLevel(t, reg, []string{"session", "pr", "request-changes"}, contracts.LevelSend)
	requireDeclaredLevel(t, reg, []string{"session", "pr", "merge"}, contracts.LevelAdmin)
	approve := []string{"session", "pr", "approve", "--name", "alpha", "--confirm", "0123456789abcdef0123456789abcdef01234567"}
	merge := []string{"session", "pr", "merge", "--name", "alpha", "--confirm", "0123456789abcdef0123456789abcdef01234567"}
	requireDecision(t, reg, merge, authz.Human(authz.RoleOwner), true)
	requireDecision(t, reg, merge, authz.Human(authz.RoleMember), false)
	requireDecision(t, reg, merge, authz.Agent(), false)
	requireDecision(t, reg, approve, authz.Agent(), false)
}

func TestReviewVerbsReachAnAgentOnItsOwnSessionOnly(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	reviews := [][]string{
		{"session", "pr", "ready"},
		{"session", "pr", "resolve", "--thread", "t"},
		{"session", "pr", "comment-line", "--path", "p", "--line", "1", "--body", "b"},
	}
	h := authzHubOver(t, st, productionRegistry(t))
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("revue"))
	for _, verb := range reviews {
		own := append(append([]string{}, verb...), "--name", "revue")
		if _, err := h.door.authorize(ctx, own); err != nil {
			t.Fatalf("an agent was refused %v on its own pull request, although the agent role reaches it as it reaches a reply: %v", verb, err)
		}
		other := append(append([]string{}, verb...), "--name", "release")
		if _, err := h.door.authorize(ctx, other); err == nil {
			t.Fatalf("a session was admitted to %v on another session", verb)
		}
		if _, err := h.door.authorize(WithLocalOperator(t.Context()), other); err != nil {
			t.Fatalf("the operator socket was refused %v: %v", verb, err)
		}
	}
}
