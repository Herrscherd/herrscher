package sessionforge_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestSessionEndReportsADetachedHeadAsDetached(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Git(t, dir, "checkout", "-q", "--detach")
	desk := mergedDesk(t, dir)
	if err := endKept(t.Context(), t, desk); !errors.Is(err, sessionforge.ErrDetached) {
		t.Fatalf("end on a detached HEAD = %v, want ErrDetached", err)
	}
}

func TestBranchResolutionReportsAnExpiredContextAsTheTimeout(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	desk := mergedDesk(t, dir)
	ctx, end := expiredContext(t.Context())
	t.Cleanup(end)
	_, err := sessionforge.PushedBranch(ctx, dir, forgefake.Repo(t))
	requireEndedContextNotBranch(t, "pushed branch", err, context.DeadlineExceeded)
	requireEndedContextNotBranch(t, "end", endKept(ctx, t, desk), context.DeadlineExceeded)
}

func TestBranchResolutionReportsACanceledContextAsTheCancellation(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	desk := mergedDesk(t, dir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := sessionforge.PushedBranch(ctx, dir, forgefake.Repo(t))
	requireEndedContextNotBranch(t, "pushed branch", err, context.Canceled)
	requireEndedContextNotBranch(t, "end", endKept(ctx, t, desk), context.Canceled)
}

func TestBranchResolutionReportsAnUnbornBranchAsUnpushed(t *testing.T) {
	dir := sessionforgetest.EmptyClone(t)
	_, err := sessionforge.PushedBranch(t.Context(), dir, forgefake.Repo(t))
	refusal, ok := errors.AsType[*sessionforge.RefusalError](err)
	if !ok || !errors.Is(err, sessionforge.ErrBranchUnpushed) || refusal.Branch != "master" {
		t.Fatalf("pushed branch on an unborn branch = %v, want master refused as not pushed", err)
	}
}

func TestBranchResolutionReportsAHeadPointingAtAMissingCommitAsAGitFailure(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	const absentCommit = "0123456789abcdef0123456789abcdef01234567"
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(absentCommit+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	desk := mergedDesk(t, dir)
	_, err := sessionforge.PushedBranch(t.Context(), dir, forgefake.Repo(t))
	if err == nil || errors.Is(err, sessionforge.ErrBranchUnpushed) || errors.Is(err, sessionforge.ErrDetached) {
		t.Fatalf("pushed branch with HEAD on a missing commit = %v, want a git failure and no branch verdict", err)
	}
	err = endKept(t.Context(), t, desk)
	if err == nil || errors.Is(err, sessionforge.ErrDetached) {
		t.Fatalf("end with HEAD on a missing commit = %v, want a git failure and no detached verdict", err)
	}
}

func TestBranchPushedKeepsAGitFailureOutOfTheUnbornVerdict(t *testing.T) {
	pushed, err := sessionforge.Pushed(t.Context(), t.TempDir(), "master")
	if err == nil || errors.Is(err, sessionforge.ErrBranchUnpushed) || pushed {
		t.Fatalf("pushed outside a repository = %v, %v, want a git failure and no unpushed verdict", pushed, err)
	}
}

func mergedDesk(t *testing.T, dir string) *sessionforge.Desk {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.RecordPullRequest(sessionforgetest.Session, forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	return sessionforge.NewDesk(sessionforgetest.Needs(st, &forgefake.Fake{}))
}

func endKept(ctx context.Context, t *testing.T, desk *sessionforge.Desk) error {
	t.Helper()
	_, err := desk.End(ctx, sessionforgetest.Session, func(context.Context, string) error {
		t.Error("the session was closed")
		return nil
	})
	return err
}

func requireEndedContextNotBranch(t *testing.T, step string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) || errors.Is(err, sessionforge.ErrBranchUnpushed) || errors.Is(err, sessionforge.ErrDetached) {
		t.Fatalf("%s under an ended context = %v, want %v and no branch verdict", step, err, want)
	}
}
