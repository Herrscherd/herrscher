package host

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

const (
	worktreeList         = "list"
	worktreeBranches     = "branches"
	worktreeDeleteBranch = "delete-branch"
	worktreePruneMerged  = "prune-merged"
	worktreeDelete       = "delete"
)

func worktreeListArgs() []string {
	return []string{worktreecmd.FamilyName, worktreeList}
}

func worktreeBranchesArgs() []string {
	return []string{worktreecmd.FamilyName, worktreeBranches, "--project", "work"}
}

func worktreeDeleteArgs() []string {
	return []string{worktreecmd.FamilyName, worktreeDelete, "--path", "/srv/herrscher/work/.herrscher-sessions/ab12/feat"}
}

func worktreeDeleteBranchArgs() []string {
	return []string{worktreecmd.FamilyName, worktreeDeleteBranch, "--project", "work", "--branch", "feat"}
}

func TestAViewerAndAMemberReadTheMountedWorktreesAndWriteNothing(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member"}), reg)
	for _, args := range [][]string{worktreeListArgs(), worktreeBranchesArgs()} {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		if routing := mountedRoute(t, reg, args[:2]); routing.writes {
			t.Fatalf("%v routed as a write: %+v", args[:2], routing)
		}
	}
}

func TestOnlyAnOperatorDeletesABranchThroughTheMountedWorktree(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "member", "chat:2": "viewer", "chat:3": "operator"}), reg)
	for _, principal := range []string{"chat:1", "chat:2"} {
		_, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), worktreeDeleteBranchArgs())
		refusal, typed := errors.AsType[*admission.DeniedError](err)
		if !typed || refusal.Refusal.Kind != authz.RefusalNeedsRole {
			t.Fatalf("%s deleting a branch: err = %v, want a needs-role refusal", principal, err)
		}
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), worktreeDeleteBranchArgs()); err != nil {
		t.Fatalf("an operator was refused worktree delete-branch through the hub: %v", err)
	}
	if routing := mountedRoute(t, reg, []string{worktreecmd.FamilyName, worktreeDeleteBranch}); !routing.writes {
		t.Fatalf("worktree delete-branch routed as a read: %+v", routing)
	}
}

func TestOnlyAnOperatorDeletesAWorktreeThroughTheMountedWorktree(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "member", "chat:2": "viewer", "chat:3": "operator"}), reg)
	for _, principal := range []string{"chat:1", "chat:2"} {
		_, err := h.door.authorize(contracts.WithPrincipal(context.Background(), principal), worktreeDeleteArgs())
		refusal, typed := errors.AsType[*admission.DeniedError](err)
		if !typed || refusal.Refusal.Kind != authz.RefusalNeedsRole {
			t.Fatalf("%s deleting a worktree: err = %v, want a needs-role refusal", principal, err)
		}
	}
	if _, err := h.door.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), worktreeDeleteArgs()); err != nil {
		t.Fatalf("an operator was refused worktree delete through the hub: %v", err)
	}
	if routing := mountedRoute(t, reg, []string{worktreecmd.FamilyName, worktreeDelete}); !routing.writes {
		t.Fatalf("worktree delete routed as a read: %+v", routing)
	}
}

func TestDeleteIsRefusedToStewardsAndSessions(t *testing.T) {
	reg := realRegistry(t)
	path := []string{worktreecmd.FamilyName, worktreeDelete}
	refused := 0
	for _, holder := range goldenHolders() {
		if !strings.HasPrefix(holder.name, "agent") && !strings.HasPrefix(holder.name, "steward") {
			continue
		}
		refused++
		if got := goldenVerdict(reg, path, holder); !strings.HasPrefix(got, "refuse:") {
			t.Fatalf("delete for %s = %s, want a refusal: a session never deletes a worktree", holder.name, got)
		}
	}
	if refused == 0 {
		t.Fatal("no session or steward holder was checked")
	}
}

func TestASessionRunsTheMountedWorktreeOnlyWhenTheOperatorAllowsIt(t *testing.T) {
	reg := productionRegistry(t)
	for _, args := range [][]string{worktreeListArgs(), worktreeBranchesArgs(), worktreeDeleteBranchArgs()} {
		synctest.Test(t, func(t *testing.T) {
			st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
			h := authzHubOver(t, st, reg)
			if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), args); err != nil {
				t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
			}
			_, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), args)
			refusal, typed := errors.AsType[*admission.DeniedError](err)
			if !typed || refusal.Refusal.Kind != authz.RefusalSessionAlone {
				t.Fatalf("a session running %v without a desk: err = %v, want a session-alone refusal", args[:2], err)
			}
			approvalTab := testApprovals(t)
			h = authzHubOver(t, st, reg, askingThrough(consentOver(st, approvalTab)))
			results := make(chan error, 1)
			go func() {
				_, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), args)
				results <- err
			}()
			id := awaitPending(t, approvalTab, 1)[0].ID
			if !answerApproval(approvalTab, id, approval.Allow) {
				t.Fatal("the operator's allow did not reach the pending approval")
			}
			if err := <-results; err != nil {
				t.Fatalf("a session's %v, allowed by the operator, was refused: %v", args[:2], err)
			}
		})
	}
}

func worktreeFacadeSubs() []string {
	return []string{"create", "pre-existing", "remove", "move", "materialize", "drop-branch"}
}

func TestAWorktreeFacadeStaysOutsideTheMountedFamily(t *testing.T) {
	reg := productionRegistry(t)
	for _, sub := range worktreeFacadeSubs() {
		args := []string{sub, "--repo", "/r", "--name", "n"}
		if !agenttools.IsWorktreeFacade(args) {
			t.Fatalf("worktree %s is not served by the facade", sub)
		}
		full := append([]string{worktreecmd.FamilyName}, args...)
		if path, _, found := reg.Index().Resolve(full); found {
			t.Fatalf("worktree %s resolved to the command %v, want none", sub, path)
		}
		if _, err := reg.Dispatch(t.Context(), full); err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("worktree %s dispatched on the host: err = %v, want the unknown command refusal", sub, err)
		}
	}
	if agenttools.IsWorktreeFacade([]string{worktreeList}) || agenttools.IsWorktreeFacade(nil) {
		t.Fatal("the facade serves worktree list or a bare worktree, want the registry")
	}
	if _, mounted := reg.Index().Mounted(worktreeListArgs()); !mounted {
		t.Fatal("worktree list is not a mounted leaf")
	}
}

func TestPruneMergedIsRefusedToStewardsAndSessions(t *testing.T) {
	reg := realRegistry(t)
	path := []string{worktreecmd.FamilyName, worktreePruneMerged}
	refused := 0
	for _, holder := range goldenHolders() {
		if !strings.HasPrefix(holder.name, "agent") && !strings.HasPrefix(holder.name, "steward") {
			continue
		}
		refused++
		if got := goldenVerdict(reg, path, holder); !strings.HasPrefix(got, "refuse:") {
			t.Fatalf("prune-merged for %s = %s, want a refusal: a session never prunes", holder.name, got)
		}
	}
	if refused == 0 {
		t.Fatal("no session or steward holder was checked")
	}
}
