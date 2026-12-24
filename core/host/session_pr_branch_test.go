package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestSessionEndReportsADetachedHeadAsDetached(t *testing.T) {
	dir := prFixtureRepo(t)
	gitIn(t.Context(), t, dir, "checkout", "-q", "--detach")
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	want := endText(t, clitext.SessionEndDetached, clitext.Params{clitext.ParamName: "alpha"})
	if _, err := endPRs(t, st, nil).endTarget(t.Context(), "alpha"); err == nil || err.Error() != want {
		t.Fatalf("endTarget on a detached HEAD = %v, want %q", err, want)
	}
}

func TestBranchResolutionReportsAnExpiredContextAsTheTimeout(t *testing.T) {
	dir := prFixtureRepo(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	ctx, end := expiredContext(t.Context())
	t.Cleanup(end)
	p := endPRs(t, st, nil)
	want := endText(t, clitext.SessionPRTimedOut, nil)
	if _, err := p.pushedBranch(ctx, i18n.English, dir, forgefake.Repo(t), nil); err == nil || err.Error() != want {
		t.Fatalf("pushedBranch under an expired context = %v, want %q", err, want)
	}
	if _, err := p.endTarget(ctx, "alpha"); err == nil || err.Error() != want {
		t.Fatalf("endTarget under an expired context = %v, want %q", err, want)
	}
}

func TestBranchResolutionReportsACanceledContextAsTheCancellation(t *testing.T) {
	dir := prFixtureRepo(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	p := endPRs(t, st, nil)
	_, err := p.pushedBranch(ctx, i18n.English, dir, forgefake.Repo(t), nil)
	requireCancellationNotBranch(t, "pushedBranch", err)
	_, err = p.endTarget(ctx, "alpha")
	requireCancellationNotBranch(t, "endTarget", err)
}

func TestBranchResolutionReportsAnUnbornBranchAsUnpushed(t *testing.T) {
	dir := prRemoteFixture(t)
	p := endPRs(t, endState(t, filepath.Join(t.TempDir(), "state.json"), dir), nil)
	want := endText(t, clitext.SessionPRUnpushed, clitext.Params{clitext.ParamBranch: "master"})
	_, err := p.pushedBranch(t.Context(), i18n.English, dir, forgefake.Repo(t), nil)
	if !errors.Is(err, errPRBranchUnpushed) || err.Error() != want {
		t.Fatalf("pushedBranch on an unborn branch = %v, want %q as the unpushed verdict", err, want)
	}
}

func TestBranchResolutionReportsAHeadPointingAtAMissingCommitAsAGitFailure(t *testing.T) {
	dir := prFixtureRepo(t)
	const absentCommit = "0123456789abcdef0123456789abcdef01234567"
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte(absentCommit+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	p := endPRs(t, st, nil)
	_, err := p.pushedBranch(t.Context(), i18n.English, dir, forgefake.Repo(t), nil)
	if err == nil || errors.Is(err, errPRBranchUnpushed) || errors.Is(err, errSessionEndDetached) {
		t.Fatalf("pushedBranch with HEAD on a missing commit = %v, want a git failure and no branch verdict", err)
	}
	_, err = p.endTarget(t.Context(), "alpha")
	if err == nil || errors.Is(err, errSessionEndDetached) {
		t.Fatalf("endTarget with HEAD on a missing commit = %v, want a git failure and no detached verdict", err)
	}
}

func TestBranchPushedKeepsAGitFailureOutOfTheUnbornVerdict(t *testing.T) {
	pushed, err := branchPushed(t.Context(), t.TempDir(), "master", nil)
	if err == nil || errors.Is(err, errPRBranchUnpushed) || pushed {
		t.Fatalf("branchPushed outside a repository = %v, %v, want a git failure and no unpushed verdict", pushed, err)
	}
}

func requireCancellationNotBranch(t *testing.T, step string, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) || errors.Is(err, errPRBranchUnpushed) || errors.Is(err, errSessionEndDetached) {
		t.Fatalf("%s under a canceled context = %v, want the cancellation and no branch verdict", step, err)
	}
}
