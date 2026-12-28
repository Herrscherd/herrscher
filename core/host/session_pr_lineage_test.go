package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionPRReviewersAndCommitsRefuseACallerOutsideItsLineage(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "lead"},
		{Name: "worker", Parent: "lead"},
		{Name: "stranger"},
	}, nil)
	reg := deskRegistry(t, st, sessionforgetest.Needs(st, nil), nil)
	h := authzHubOver(t, st, reg)
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	for _, verb := range []string{"reviewers", "commits"} {
		for _, format := range [][]string{nil, {"--json"}} {
			base := append([]string{"session", "pr", verb}, format...)
			if _, err := h.door.authorize(ctx, append(append([]string{}, base...), "--name", "worker")); err != nil {
				t.Fatalf("lead was refused %s of its subtree with %v: %v", verb, format, err)
			}
			if _, err := h.door.authorize(ctx, append(append([]string{}, base...), "--name", "stranger")); err == nil {
				t.Fatalf("lead must not read %s of a session it did not delegate with %v", verb, format)
			}
		}
	}
}
