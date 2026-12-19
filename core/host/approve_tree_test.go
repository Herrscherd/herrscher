package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	approveRuns = iota
	approveAsks
	approveNever
)

func approveVerdict(reg *cli.Registry, principal authz.Principal, holder authz.Holder, path []string) int {
	request := authz.RequestOf(reg.Index().Verb(path))
	request.Principal = principal
	if ok, _ := authz.Decide(request, holder); ok {
		return approveRuns
	}
	if authz.Escalable(request, holder) {
		return approveAsks
	}
	return approveNever
}

func TestApproveVerbsAreDecidedByTheirTreeNodeForSessions(t *testing.T) {
	reg := productionRegistry(t)
	session := authz.SessionPrincipal("revue")
	cases := []struct {
		verb           string
		agent, steward int
	}{
		{"list", approveRuns, approveRuns},
		{"granted", approveRuns, approveRuns},
		{"rules", approveRuns, approveRuns},
		{"ask", approveRuns, approveRuns},
		{"rule", approveAsks, approveAsks},
		{"mode", approveAsks, approveAsks},
		{"allow", approveNever, approveNever},
		{"deny", approveNever, approveNever},
		{"defaults", approveNever, approveNever},
		{"quiet", approveNever, approveNever},
	}
	for _, tc := range cases {
		path := []string{nsApprove, tc.verb}
		if got := approveVerdict(reg, session, authz.Agent(), path); got != tc.agent {
			t.Errorf("agent %v = %d, want %d (0 runs, 1 asks, 2 never)", path, got, tc.agent)
		}
		if got := approveVerdict(reg, session, authz.Steward(), path); got != tc.steward {
			t.Errorf("steward %v = %d, want %d (0 runs, 1 asks, 2 never)", path, got, tc.steward)
		}
	}
}

func TestApproveDefaultsIsRefusedToEverySessionRoleThroughTheTree(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	for _, session := range []string{"revue", "lead"} {
		ctx := withSessionPrincipal(context.Background(), session)
		kind, refused := hubRefusal(ctx, h, []string{nsApprove, "defaults"})
		if !refused || kind != authz.RefusalNeverForSession {
			t.Fatalf("session %q ran approve defaults or was refused as %v (typed %v), want never-for-session", session, kind, refused)
		}
	}
}
