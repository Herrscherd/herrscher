package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApproveVerbsAreDecidedByTheirLeafThroughTheHub(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:2": "operator", "chat:3": "member", "chat:4": "viewer"})
	h := authzHubWithApprovals(t, st, newApprovalTableWithNoMountedLeaf(io.Discard))
	for _, tc := range []struct {
		name    string
		who     string
		args    []string
		refused bool
	}{
		{"an agent lists the approvals", "session:revue", []string{"approve", "list"}, false},
		{"an agent reads the granted count", "session:revue", []string{"approve", "granted"}, false},
		{"an agent reads its own rules", "session:revue", []string{"approve", "rules", "--session", "revue"}, false},
		{"an agent asks for itself", "session:revue", []string{"approve", "ask", "--session", "revue", "--tool", "Bash"}, false},
		{"an agent allows an approval", "session:revue", []string{"approve", "allow", "abc"}, true},
		{"an agent denies an approval", "session:revue", []string{"approve", "deny", "abc"}, true},
		{"an agent sets the defaults", "session:revue", []string{"approve", "defaults", "--mode", "ask"}, true},
		{"a viewer lists the approvals", "chat:4", []string{"approve", "list"}, false},
		{"a viewer cannot allow an approval", "chat:4", []string{"approve", "allow", "abc"}, true},
		{"a member cannot allow an approval", "chat:3", []string{"approve", "allow", "abc"}, true},
		{"an operator allows an approval", "chat:2", []string{"approve", "allow", "abc"}, false},
		{"an operator sets the defaults", "chat:2", []string{"approve", "defaults", "--mode", "ask"}, false},
	} {
		ctx := contracts.WithPrincipal(context.Background(), tc.who)
		if strings.HasPrefix(tc.who, "session:") {
			ctx = authz.WithPrincipal(context.Background(), authz.SessionPrincipal(strings.TrimPrefix(tc.who, "session:")))
		}
		_, err := h.authorize(ctx, tc.args)
		if refused := err != nil; refused != tc.refused {
			t.Errorf("%s: refused = %v (%v), want %v", tc.name, refused, err, tc.refused)
		}
	}
}

func TestApproveAskIsNeverAnnouncedAndHoldsTheApprovalWait(t *testing.T) {
	reg := productionRegistry(t)
	ask, ok := reg.Index().Mounted([]string{nsApprove, "ask"})
	if !ok {
		t.Fatal("approve ask is not mounted")
	}
	if ask.Announced {
		t.Error("approve ask must not be announced: its hook asks every tool call")
	}
	if ask.Bound != hookDeskBound() {
		t.Errorf("approve ask bound = %v, want the desk bound %v", ask.Bound, hookDeskBound())
	}
	mode, ok := reg.Index().Mounted([]string{nsApprove, "mode"})
	if !ok {
		t.Fatal("approve mode is not mounted")
	}
	if want := manager.MCPOperationTimeout + manager.MCPRefreshMargin; mode.Bound != want {
		t.Errorf("approve mode bound = %v, want the refresh bound %v", mode.Bound, want)
	}
	if mode.Bound <= manager.MCPOperationTimeout {
		t.Errorf("approve mode bound = %v must exceed the MCP operation timeout %v, the hub must not cut the refresh", mode.Bound, manager.MCPOperationTimeout)
	}
}

func TestApproveHumanDecidesAreTheLeavesThatChangeAnApprovalSetting(t *testing.T) {
	reg := productionRegistry(t)
	for _, tc := range []struct {
		subject string
		human   bool
	}{
		{"herrscher approve allow abc", true},
		{"herrscher approve mode s1 strict", true},
		{"herrscher approve rule allow Bash(ls)", true},
		{"herrscher approve deny abc", false},
		{"herrscher approve list", false},
		{"herrscher approve granted", false},
		{"herrscher approve rules", false},
	} {
		got := approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: tc.subject}, reg.Index())
		if got != tc.human {
			t.Errorf("RequiresHuman(%q) = %v, want %v", tc.subject, got, tc.human)
		}
	}
}

func TestAReconciledFalseLeafIsCutAtItsDeclaredBound(t *testing.T) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name("slowfam"), contracts.RoleOperator,
		contracts.Leaf(name("wait"), contracts.EffectRead, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			select {
			case <-ctx.Done():
				return contracts.Result{}, ctx.Err()
			case <-time.After(5 * time.Second):
				return contracts.DataResult("not cut"), nil
			}
		}).Bound(20*time.Millisecond),
	).Reconciled(false)
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: reg, live: make(map[string]liveSession)})
	_, err := h.dispatchAuthorized(context.Background(), []string{"slowfam", "wait"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a leaf that skips the dispatch lock must be cut at its bound, got %v", err)
	}
}

func TestApproveRoutesFollowTheDaemonFactOfTheirLeaf(t *testing.T) {
	reg := productionRegistry(t)
	for _, tc := range []struct {
		verb   string
		daemon contracts.Daemon
	}{
		{"ask", contracts.DaemonRequired},
		{"list", contracts.DaemonIfRunning},
		{"granted", contracts.DaemonIfRunning},
		{"rules", contracts.DaemonIfRunning},
		{"allow", contracts.DaemonIfRunning},
		{"deny", contracts.DaemonIfRunning},
		{"defaults", contracts.DaemonIfRunning},
		{"rule", contracts.DaemonIfRunning},
		{"mode", contracts.DaemonIfRunning},
	} {
		if got := mountedRoute(t, reg, []string{nsApprove, tc.verb}).daemon; got != tc.daemon {
			t.Errorf("approve %s routes to %v, want %v", tc.verb, got, tc.daemon)
		}
	}
}

func TestApproveAskAtTheCeilingIsRefusedByTheDeskBeforeTheHubCuts(t *testing.T) {
	ask, ok := productionRegistry(t).Index().Mounted([]string{nsApprove, "ask"})
	if !ok {
		t.Fatal("approve ask is not mounted")
	}
	synctest.Test(t, func(t *testing.T) {
		desk := newStoredWaitDesk(t, state.MaxApprovalWait)
		ctx, cancel := context.WithTimeout(context.Background(), ask.Bound)
		defer cancel()
		started := time.Now()
		decision, _ := desk.decideFor(ctx, tokenConsumer, "s1", approval.Request{Tool: "Bash", Subject: "git push"})
		elapsed := time.Since(started)
		if decision != approval.Deny {
			t.Fatalf("an unanswered question must be refused, got %q", decision)
		}
		if ctx.Err() != nil {
			t.Fatalf("the hub cut approve ask before the desk refused it: %v", ctx.Err())
		}
		if elapsed != state.MaxApprovalWait {
			t.Fatalf("the desk refused after %v, want its ceiling %v", elapsed, state.MaxApprovalWait)
		}
	})
}

func approvePrincipalContext(who string) context.Context {
	if session, isSession := strings.CutPrefix(who, "session:"); isSession {
		return authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session))
	}
	if who == "local" {
		return WithLocalOperator(context.Background())
	}
	if device, isDevice := strings.CutPrefix(who, "device:"); isDevice {
		return authz.WithPrincipal(context.Background(), authz.DevicePrincipal(device))
	}
	return contracts.WithPrincipal(context.Background(), who)
}

func TestApproveDecisionsPerPrincipalThroughTheHub(t *testing.T) {
	sessions := []state.Session{{Name: "revue"}, {Name: "lead"}, {Name: "support", Guest: true}}
	for _, tc := range []struct {
		table   string
		roles   map[string]string
		who     string
		args    []string
		refused bool
	}{
		{"with roles", approveRoleTable(), "local", []string{"approve", "allow", "abc"}, false},
		{"with roles", approveRoleTable(), "local", []string{"approve", "rule", "allow Read(*)"}, false},
		{"with roles", approveRoleTable(), "device:0123", []string{"approve", "allow", "abc"}, false},
		{"with roles", approveRoleTable(), "device:0123", []string{"approve", "defaults", "--mode", "ask"}, false},
		{"with roles", approveRoleTable(), "chat:2", []string{"approve", "allow", "abc"}, false},
		{"with roles", approveRoleTable(), "chat:3", []string{"approve", "ask", "--session", "revue", "--tool", "Bash"}, false},
		{"with roles", approveRoleTable(), "chat:3", []string{"approve", "allow", "abc"}, true},
		{"with roles", approveRoleTable(), "chat:4", []string{"approve", "list"}, false},
		{"with roles", approveRoleTable(), "chat:4", []string{"approve", "ask", "--session", "revue", "--tool", "Bash"}, true},
		{"with roles", approveRoleTable(), "session:support", []string{"approve", "granted"}, false},
		{"with roles", approveRoleTable(), "session:support", []string{"approve", "ask", "--session", "support", "--tool", "Bash"}, true},
		{"with roles", approveRoleTable(), "session:lead", []string{"approve", "ask", "--session", "lead", "--tool", "Bash"}, false},
		{"with roles", approveRoleTable(), "session:lead", []string{"approve", "allow", "abc"}, true},
		{"with roles", approveRoleTable(), "session:lead", []string{"approve", "mode", "--session", "lead", "--mode", "strict"}, true},
		{"with roles", approveRoleTable(), "session:revue", []string{"approve", "ask", "--session", "revue", "--tool", "Bash"}, false},
		{"with roles", approveRoleTable(), "session:revue", []string{"approve", "rule", "--session", "revue", "allow Read(*)"}, true},
		{"without roles", nil, "local", []string{"approve", "allow", "abc"}, false},
		{"without roles", nil, "session:revue", []string{"approve", "ask", "--session", "revue", "--tool", "Bash"}, false},
		{"without roles", nil, "session:revue", []string{"approve", "allow", "abc"}, true},
	} {
		st := authzState(t, sessions, tc.roles)
		linkDeviceToPerson(t, st, "0123")
		h := authzHubWithApprovals(t, st, newApprovalTableWithNoMountedLeaf(io.Discard))
		_, err := h.authorize(approvePrincipalContext(tc.who), tc.args)
		if refused := err != nil; refused != tc.refused {
			t.Errorf("%s, %s %v: refused = %v (%v), want %v", tc.table, tc.who, tc.args, refused, err, tc.refused)
		}
	}
}

func approveRoleTable() map[string]string {
	return map[string]string{"chat:2": "operator", "chat:3": "member", "chat:4": "viewer", "device:0123": "owner", authz.SessionPrefix + "lead": "steward"}
}

func approveErrorIn(t *testing.T, operator i18n.Language, sessions []state.Session, args []string) string {
	t.Helper()
	st := authzState(t, sessions, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(operator), io.Discard, st, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil), nil); err != nil {
		t.Fatal(err)
	}
	localizeCommandErrors(clitext.NewMessages(), clitext.NewMessages(), reg, st, newOperatorLanguage(operator))
	_, err := reg.Dispatch(context.Background(), args)
	if err == nil {
		t.Fatalf("%v succeeded, want an error", args)
	}
	return err.Error()
}

func TestTheErrorsOfApproveSpeakTheLanguageOfTheSessionTheyName(t *testing.T) {
	for _, args := range [][]string{
		{nsApprove, "mode", "--session", "lead", "--mode", "bogus"},
		{nsApprove, "ask", "--session", "lead", "--tool", "Bash"},
	} {
		english := approveErrorIn(t, i18n.English, nil, args)
		french := approveErrorIn(t, i18n.French, nil, args)
		if english == french {
			t.Fatalf("%v: the french and english errors are identical, the test proves nothing", args)
		}
		if got := approveErrorIn(t, i18n.English, []state.Session{{Name: "lead", Language: "fr"}}, args); got != french {
			t.Errorf("%v: error %q, want the french error %q of the session it names", args, got, french)
		}
	}
}
