package sessionforge_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRetirementDeletesAMergedBranchAfterAnOrdinaryMerge(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	head := gitOut(t, dir, "rev-parse", "HEAD")
	retirement := planRetirement(t, dir, mergedRecord(head))

	sessionforgetest.Git(t, dir, "checkout", "-q", sessionforgetest.Base)
	sessionforgetest.Git(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "--no-ff", "-m", "merge", sessionforgetest.Branch)
	sessionforgetest.Git(t, dir, "push", "-q", checkout.OriginRemote, sessionforgetest.Base)

	ended := retirement.Run(t.Context())
	if ended.Remote != sessionforge.BranchDeleted || ended.Local != sessionforge.BranchDeleted {
		t.Fatalf("ended = %+v, want the remote and the local branch deleted", ended)
	}
	requireBranchGone(t, dir, sessionforgetest.Branch)
}

func TestRetirementDeletesASquashMergedBranchThroughThePullRequestRef(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	head := gitOut(t, dir, "rev-parse", "HEAD")
	sessionforgetest.Git(t, dir, "push", "-q", checkout.OriginRemote, head+":refs/pull/"+strconv.Itoa(forgefake.Number)+"/head")
	retirement := planRetirement(t, dir, mergedRecord(head))

	sessionforgetest.Git(t, dir, "checkout", "-q", sessionforgetest.Base)
	ended := retirement.Run(t.Context())
	if ended.Remote != sessionforge.BranchDeleted || ended.Local != sessionforge.BranchDeleted {
		t.Fatalf("ended = %+v, want the squash merged branch deleted here and on origin", ended)
	}
	requireBranchGone(t, dir, sessionforgetest.Branch)
}

func TestRetirementRefusesABranchWithACommitOnlyOnThisMachine(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	head := gitOut(t, dir, "rev-parse", "HEAD")
	sessionforgetest.Commit(t, dir, "v3\n")

	_, err := sessionforge.NewDesk(sessionforgetest.Needs(stateOf(t, dir, mergedRecord(head)), &forgefake.Fake{})).PlanRetirement(t.Context(), sessionforgetest.Session)
	if !errors.Is(err, sessionforge.ErrCommitsUnpushed) {
		t.Fatalf("plan with a local commit = %v, want ErrCommitsUnpushed", err)
	}
	requireBranchKept(t, dir, sessionforgetest.Branch)
}

func TestRetirementPlansNothingForAPullRequestClosedWithoutMerge(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	head := gitOut(t, dir, "rev-parse", "HEAD")
	record := mergedRecord(head)
	record.State = contracts.PullRequestClosed
	desk := sessionforge.NewDesk(sessionforgetest.Needs(stateOf(t, dir, record), &forgefake.Fake{}))

	retirement, err := desk.PlanRetirement(t.Context(), sessionforgetest.Session)
	if !errors.Is(err, sessionforge.ErrNothingToRetire) || retirement != nil {
		t.Fatalf("plan for a closed pull request = %v, %v, want nothing", retirement, err)
	}
	requireBranchKept(t, dir, sessionforgetest.Branch)
}

func TestRetirementRefusesWhenOriginCannotBeVerified(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	head := gitOut(t, dir, "rev-parse", "HEAD")
	sessionforgetest.Git(t, dir, "remote", "remove", checkout.OriginRemote)
	desk := sessionforge.NewDesk(sessionforgetest.Needs(stateOf(t, dir, mergedRecord(head)), &forgefake.Fake{}))

	retirement, err := desk.PlanRetirement(t.Context(), sessionforgetest.Session)
	if err == nil || retirement != nil {
		t.Fatalf("plan without origin = %v, %v, want a refusal", retirement, err)
	}
	requireBranchKept(t, dir, sessionforgetest.Branch)
}

func mergedRecord(head string) forge.PullRequestRecord {
	return forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged, HeadSHA: head}
}

func stateOf(t *testing.T, dir string, record forge.PullRequestRecord) *state.State {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest(sessionforgetest.Session, record); err != nil {
		t.Fatal(err)
	}
	return st
}

func planRetirement(t *testing.T, dir string, record forge.PullRequestRecord) *sessionforge.Retirement {
	t.Helper()
	desk := sessionforge.NewDesk(sessionforgetest.Needs(stateOf(t, dir, record), &forgefake.Fake{}))
	retirement, err := desk.PlanRetirement(t.Context(), sessionforgetest.Session)
	if err != nil || retirement == nil {
		t.Fatalf("plan = %v, %v, want a retirement", retirement, err)
	}
	return retirement
}

func requireBranchGone(t *testing.T, dir, branch string) {
	t.Helper()
	if gitOK(t, dir, "rev-parse", "--verify", "-q", "refs/heads/"+branch) {
		t.Fatalf("local branch %s still exists", branch)
	}
	if listed := gitOut(t, dir, "ls-remote", "--heads", checkout.OriginRemote, branch); listed != "" {
		t.Fatalf("origin still has %s: %s", branch, listed)
	}
}

func requireBranchKept(t *testing.T, dir, branch string) {
	t.Helper()
	if !gitOK(t, dir, "rev-parse", "--verify", "-q", "refs/heads/"+branch) {
		t.Fatalf("local branch %s was deleted", branch)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := gitenv.Command(t.Context(), args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func gitOK(t *testing.T, dir string, args ...string) bool {
	t.Helper()
	cmd := gitenv.Command(t.Context(), args...)
	cmd.Dir = dir
	return cmd.Run() == nil
}
