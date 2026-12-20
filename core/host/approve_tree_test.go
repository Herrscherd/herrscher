package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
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
		{"rule", approveNever, approveNever},
		{"mode", approveNever, approveNever},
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

func TestApproveRoutesAreDeclaredByTheTree(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, approveFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}); err != nil {
		t.Fatal(err)
	}
	allow := commandRouteOf(reg.Index(), []string{nsApprove, verbAllow}, false)
	if allow.daemon != contracts.DaemonIfRunning || !allow.writes {
		t.Fatalf("approve allow route = %+v, want daemon if running and writes", allow)
	}
	ask := commandRouteOf(reg.Index(), []string{nsApprove, "ask"}, false)
	if ask.daemon != contracts.DaemonRequired || !ask.writes {
		t.Fatalf("approve ask route = %+v, want daemon required and writes", ask)
	}
}

func TestApproveAllowDenyAndAskDoNotHoldTheDispatchLock(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, approveFamily{cliMessages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}); err != nil {
		t.Fatal(err)
	}
	h := &hub{reg: reg}
	for _, verb := range []string{verbAllow, verbDeny} {
		if h.reconciles([]string{nsApprove, verb}) {
			t.Fatalf("approve %s reconciles: an answer must not wait behind a long command", verb)
		}
	}
	if h.reconciles([]string{nsApprove, "ask"}) {
		t.Fatal("approve ask reconciles: it would hold the dispatch lock for the whole wait for an answer")
	}
	if announcedRun(reg.Index(), []string{nsApprove, "ask"}) {
		t.Fatal("approve ask is announced, but the hook asks at each tool call")
	}
	if !announcedRun(reg.Index(), []string{nsApprove, verbAllow}) {
		t.Fatal("approve allow is not announced")
	}
}
