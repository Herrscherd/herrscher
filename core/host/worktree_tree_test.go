package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/route"
)

func worktreeListArgs() []string {
	return []string{nsWorktree, verbWorktreeList}
}

func worktreeBranchesArgs() []string {
	return []string{nsWorktree, verbWorktreeBranches, "--project", "work"}
}

func worktreeDeleteBranchArgs() []string {
	return []string{nsWorktree, verbWorktreeDeleteBranch, "--project", "work", "--branch", "feat"}
}

func TestAViewerAndAMemberReadTheMountedWorktreesAndWriteNothing(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "viewer", "chat:2": "member"}), reg)
	for _, args := range [][]string{worktreeListArgs(), worktreeBranchesArgs()} {
		for _, principal := range []string{"chat:1", "chat:2"} {
			if _, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), args); err != nil {
				t.Fatalf("%s was refused %v through the hub: %v", principal, args[:2], err)
			}
		}
		if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, args[:2])); routing.writes {
			t.Fatalf("%v routed as a write: %+v", args[:2], routing)
		}
	}
}

func TestOnlyAnOperatorDeletesABranchThroughTheMountedWorktree(t *testing.T) {
	reg := productionRegistry(t)
	h := authzHubOver(t, authzState(t, nil, map[string]string{"chat:1": "member", "chat:2": "viewer", "chat:3": "operator"}), reg)
	for _, principal := range []string{"chat:1", "chat:2"} {
		_, err := h.authorize(contracts.WithPrincipal(context.Background(), principal), worktreeDeleteBranchArgs())
		refusal, typed := errors.AsType[*accessDeniedError](err)
		if !typed || refusal.Refusal.Kind != authz.RefusalNeedsRole {
			t.Fatalf("%s deleting a branch: err = %v, want a needs-role refusal", principal, err)
		}
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), worktreeDeleteBranchArgs()); err != nil {
		t.Fatalf("an operator was refused worktree delete-branch through the hub: %v", err)
	}
	if routing := commandRouteOf(reg.Index(), mountedLeaf(t, reg, []string{nsWorktree, verbWorktreeDeleteBranch})); !routing.writes {
		t.Fatalf("worktree delete-branch routed as a read: %+v", routing)
	}
}

func TestASessionRunsTheMountedWorktreeOnlyWhenTheOperatorAllowsIt(t *testing.T) {
	reg := productionRegistry(t)
	for _, args := range [][]string{worktreeListArgs(), worktreeBranchesArgs(), worktreeDeleteBranchArgs()} {
		synctest.Test(t, func(t *testing.T) {
			st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
			h := authzHubOver(t, st, reg)
			if _, err := h.authorize(withSessionPrincipal(context.Background(), "lead"), args); err != nil {
				t.Fatalf("a steward was refused %v through the hub: %v", args[:2], err)
			}
			_, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), args)
			refusal, typed := errors.AsType[*accessDeniedError](err)
			if !typed || refusal.Refusal.Kind != authz.RefusalSessionAlone {
				t.Fatalf("a session running %v without a desk: err = %v, want a session-alone refusal", args[:2], err)
			}
			approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
			h.desk = hubDesk(st, approvalTab, newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
			results := make(chan error, 1)
			go func() {
				_, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), args)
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

func TestAWorktreeFacadeStaysOutsideTheMountedFamily(t *testing.T) {
	reg := productionRegistry(t)
	noTerminal := func(string) bool { return false }
	for _, sub := range route.WorktreeFacades() {
		args := []string{sub, "--repo", "/r", "--name", "n"}
		if target := route.Resolve(nsWorktree, args, noTerminal); target != route.TargetWorktreeFacade {
			t.Fatalf("worktree %s routed to %v, want the facade", sub, target)
		}
		full := append([]string{nsWorktree}, args...)
		if path, _, found := reg.Index().Resolve(full); found {
			t.Fatalf("worktree %s resolved to the command %v, want none", sub, path)
		}
		if _, err := reg.Dispatch(t.Context(), full); err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("worktree %s dispatched on the host: err = %v, want the unknown command refusal", sub, err)
		}
	}
	if target := route.Resolve(nsWorktree, []string{verbWorktreeList}, noTerminal); target != route.TargetVerb {
		t.Fatalf("worktree list routed to %v, want the verb handler", target)
	}
	if _, mounted := reg.Index().Mounted(worktreeListArgs()); !mounted {
		t.Fatal("worktree list is not a mounted leaf")
	}
}
