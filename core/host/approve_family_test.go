package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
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
			ctx = withSessionPrincipal(context.Background(), strings.TrimPrefix(tc.who, "session:"))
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
	if ask.Bound != state.MaxApprovalWait {
		t.Errorf("approve ask bound = %v, want the approval wait %v", ask.Bound, state.MaxApprovalWait)
	}
	mode, ok := reg.Index().Mounted([]string{nsApprove, "mode"})
	if !ok {
		t.Fatal("approve mode is not mounted")
	}
	if mode.Bound != manager.MCPOperationTimeout {
		t.Errorf("approve mode bound = %v, want the refresh bound %v", mode.Bound, manager.MCPOperationTimeout)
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
	if err := mountNative(reg, node); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: reg, live: make(map[string]liveSession)})
	_, err := h.dispatchAuthorized(context.Background(), []string{"slowfam", "wait"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a leaf that skips the dispatch lock must be cut at its bound, got %v", err)
	}
}

func TestApproveRoutesFollowTheDaemonFactOfTheirLeaf(t *testing.T) {
	index := productionRegistry(t).Index()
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
		if got := commandRouteOf(index, contracts.Cmd{Path: []string{nsApprove, tc.verb}}).daemon; got != tc.daemon {
			t.Errorf("approve %s routes to %v, want %v", tc.verb, got, tc.daemon)
		}
	}
}
