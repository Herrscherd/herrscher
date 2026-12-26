package forgecmd_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func endState(t *testing.T, path, dir string) *state.State {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", ChannelID: "chan-alpha", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

const forgeHeadRef = "refs/pull/42/head"

type closer func(ctx context.Context, session string) error

func endNeeds(st *state.State) sessionforge.Needs {
	return sessionforgetest.Needs(st, &forgefake.Fake{})
}

func endSession(t *testing.T, needs sessionforge.Needs, closeSession closer) (string, error) {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	mount := commandNeeds(needs)
	mount.Close = closeSession
	return dispatchText(operator(t.Context()), mounted(t, mount), []string{"session", "end", "--name", "alpha"})
}

func endGit(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := gitenv.Command(t.Context(), args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func remoteHasBranch(t *testing.T, dir string) bool {
	t.Helper()
	out, err := endGit(t, dir, "ls-remote", "--heads", checkout.OriginRemote, "refs/heads/feat")
	if err != nil {
		t.Fatal(err)
	}
	return out != ""
}

func localHasBranch(t *testing.T, dir string) bool {
	t.Helper()
	_, err := endGit(t, dir, "rev-parse", "--verify", "--quiet", "refs/heads/feat")
	return err == nil
}

func endRefusal(t *testing.T, st *state.State, want error) {
	t.Helper()
	closed := false
	_, err := endSession(t, endNeeds(st), func(context.Context, string) error {
		closed = true
		return nil
	})
	if !errors.Is(err, want) {
		t.Fatalf("end error = %v, want %v", err, want)
	}
	if closed {
		t.Fatal("end closed the session despite the refusal")
	}
}

func TestSessionEndRefusesASessionWithoutPullRequest(t *testing.T) {
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), sessionforgetest.Clone(t))
	endRefusal(t, st, sessionforge.ErrNothingToEnd)
}

func TestSessionEndRefusesAnOpenPullRequest(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestOpen}); err != nil {
		t.Fatal(err)
	}
	endRefusal(t, st, sessionforge.ErrStillOpen)
}

func TestSessionEndRefusesUncommittedChanges(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	sessionforgetest.Write(t, dir, "dirty\n")
	endRefusal(t, st, sessionforge.ErrUncommitted)
}

func TestSessionEndRefusesCommitsNotPushed(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	sessionforgetest.Commit(t, dir, "v3\n")
	endRefusal(t, st, sessionforge.ErrCommitsUnpushed)
}

func TestSessionEndClosesAndDeletesTheMergedBranches(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	sessionforgetest.Git(t, dir, "checkout", "-q", "master")
	sessionforgetest.Git(t, dir, "merge", "-q", "--ff-only", "feat")
	sessionforgetest.Git(t, dir, "checkout", "-q", "feat")

	closed := 0
	closeSession := func(ctx context.Context, _ string) error {
		closed++
		_, err := checkout.Git(ctx, dir, nil, "checkout", "-q", "master")
		return err
	}
	out, err := endSession(t, endNeeds(st), closeSession)
	if err != nil {
		t.Fatal(err)
	}
	if closed != 1 {
		t.Fatalf("session closed %d times, want 1", closed)
	}
	if remoteHasBranch(t, dir) {
		t.Fatal("remote branch feat still exists after a merged end")
	}
	if localHasBranch(t, dir) {
		t.Fatal("local branch feat still exists after a merged end")
	}
	if !strings.Contains(out, englishText(t, clitext.SessionEndRemoteDeleted, clitext.Params{clitext.ParamBranch: "feat"})) {
		t.Fatalf("end output %q does not report the remote deletion", out)
	}
}

func TestSessionEndKeepsTheRemoteBranchOfAClosedPullRequest(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestClosed}); err != nil {
		t.Fatal(err)
	}
	closeSession := func(ctx context.Context, _ string) error {
		_, err := checkout.Git(ctx, dir, nil, "checkout", "-q", "master")
		return err
	}
	out, err := endSession(t, endNeeds(st), closeSession)
	if err != nil {
		t.Fatal(err)
	}
	if !remoteHasBranch(t, dir) {
		t.Fatal("remote branch feat was deleted for a closed, not merged, pull request")
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted although git refuses to delete an unmerged branch")
	}
	if !strings.Contains(out, englishText(t, clitext.SessionEndLocalKept, clitext.Params{clitext.ParamBranch: "feat"})) {
		t.Fatalf("end output %q does not report the kept local branch", out)
	}
}

func mergedFeatureFixture(t *testing.T) (string, *state.State, string) {
	t.Helper()
	dir := sessionforgetest.Clone(t)
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	head, err := endGit(t, dir, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged, HeadSHA: head}); err != nil {
		t.Fatal(err)
	}
	sessionforgetest.Git(t, dir, "checkout", "-q", "master")
	sessionforgetest.Git(t, dir, "merge", "-q", "--squash", "feat")
	sessionforgetest.Git(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "squash")
	sessionforgetest.Git(t, dir, "checkout", "-q", "feat")
	sessionforgetest.Git(t, dir, "push", "-q", checkout.OriginRemote, "--delete", "feat")
	sessionforgetest.Git(t, dir, "update-ref", "-d", "refs/remotes/origin/feat")
	return dir, st, head
}

func masterCloser(t *testing.T, dir string) func(context.Context, string) error {
	t.Helper()
	return func(ctx context.Context, _ string) error {
		_, err := checkout.Git(ctx, dir, nil, "checkout", "-q", "master")
		return err
	}
}

func pushPullRequestHead(t *testing.T, dir, head string) {
	t.Helper()
	sessionforgetest.Git(t, dir, "push", "-q", checkout.OriginRemote, head+":"+forgeHeadRef)
}

type gitIntercept func(ctx context.Context, args []string) (handled bool, out string, err error)

func interceptGit(needs sessionforge.Needs, intercept gitIntercept) sessionforge.Needs {
	next := needs.Git
	needs.Git = func(ctx context.Context, dir string, env []string, args ...string) (string, error) {
		if handled, out, err := intercept(ctx, args); handled {
			return out, err
		}
		return next(ctx, dir, env, args...)
	}
	return needs
}

func isPullRequestHeadRead(args []string) bool {
	return slices.Contains(args, "ls-remote") && slices.Contains(args, forgeHeadRef)
}

func TestSessionEndAcceptsASquashMergedPullRequest(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	out, err := endSession(t, endNeeds(st), masterCloser(t, dir))
	if err != nil {
		t.Fatalf("a squash-merged session was refused: %v", err)
	}
	if localHasBranch(t, dir) {
		t.Fatal("local branch feat still exists after a squash-merged end")
	}
	if remoteHasBranch(t, dir) {
		t.Fatal("remote branch feat still exists after a squash-merged end")
	}
	want := englishText(t, clitext.SessionEndLocalDeleted, clitext.Params{clitext.ParamBranch: "feat"})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not report the forced local deletion", out)
	}
}

func TestSessionEndKeepsTheLocalBranchWhenTheForgeRefDiffers(t *testing.T) {
	dir, st, _ := mergedFeatureFixture(t)
	needs := interceptGit(endNeeds(st), func(_ context.Context, args []string) (bool, string, error) {
		if !isPullRequestHeadRead(args) {
			return false, "", nil
		}
		return true, "0000000000000000000000000000000000000001\t" + forgeHeadRef, nil
	})
	out, err := endSession(t, needs, masterCloser(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted although the forge ref differs from HEAD")
	}
	want := englishText(t, clitext.SessionEndLocalUnverified, clitext.Params{clitext.ParamBranch: "feat"})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not signal the kept branch", out)
	}
}

func TestSessionEndKeepsTheLocalBranchWhenTheForgeRefCannotBeRead(t *testing.T) {
	dir, st, _ := mergedFeatureFixture(t)
	needs := interceptGit(endNeeds(st), func(_ context.Context, args []string) (bool, string, error) {
		if !isPullRequestHeadRead(args) {
			return false, "", nil
		}
		return true, "", errors.New("ls-remote refused")
	})
	out, err := endSession(t, needs, masterCloser(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted although the forge ref could not be read")
	}
	want := englishText(t, clitext.SessionEndLocalUnverified, clitext.Params{clitext.ParamBranch: "feat"})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not signal the kept branch", out)
	}
}

func TestSessionEndKeepsTheLocalBranchWhenItMovedBeforeDeletion(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	needs := interceptGit(endNeeds(st), func(ctx context.Context, args []string) (bool, string, error) {
		if slices.Contains(args, "update-ref") {
			if _, err := checkout.Git(ctx, dir, nil, "update-ref", "refs/heads/feat", "master"); err != nil {
				t.Error(err)
			}
		}
		return false, "", nil
	})
	out, err := endSession(t, needs, masterCloser(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted although it moved after the forge check")
	}
	want := englishText(t, clitext.SessionEndLocalUnverified, clitext.Params{clitext.ParamBranch: "feat"})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not signal the kept branch", out)
	}
}

func TestSessionEndKeepsTheBranchWhenHeadMovedPastTheMergedHeadWithCommitsNotPushed(t *testing.T) {
	dir, st, _ := mergedFeatureFixture(t)
	sessionforgetest.Commit(t, dir, "after merge\n")
	endRefusal(t, st, sessionforge.ErrCommitsUnpushed)
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was removed although it holds commits not pushed")
	}
}

func TestSessionEndKeepsTheBranchCheckedOutInTheMainCheckout(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	out, err := endSession(t, endNeeds(st), func(context.Context, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted while the main checkout still has it")
	}
	want := englishText(t, clitext.SessionEndLocalCheckedOut, clitext.Params{clitext.ParamBranch: "feat", clitext.ParamPath: dir})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not signal the checked out branch", out)
	}
}

func TestSessionEndKeepsTheBranchCheckedOutInAWorktree(t *testing.T) {
	dir, _, head := mergedFeatureFixture(t)
	sessionforgetest.Git(t, dir, "checkout", "-q", "master")
	worktree := filepath.Join(t.TempDir(), "wt")
	sessionforgetest.Git(t, dir, "worktree", "add", "-q", worktree, "feat")
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), worktree)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged, HeadSHA: head}); err != nil {
		t.Fatal(err)
	}
	pushPullRequestHead(t, dir, head)
	out, err := endSession(t, endNeeds(st), func(context.Context, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted while a worktree still has it checked out")
	}
	want := englishText(t, clitext.SessionEndLocalCheckedOut, clitext.Params{clitext.ParamBranch: "feat", clitext.ParamPath: worktree})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not signal the checked out branch", out)
	}
}

func TestSessionEndReportsARemoteBranchThatCouldNotBeDeleted(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	needs := interceptGit(endNeeds(st), func(_ context.Context, args []string) (bool, string, error) {
		if slices.Contains(args, "--heads") {
			return true, head + "\trefs/heads/feat", nil
		}
		if slices.Contains(args, "--delete") {
			return true, "", errors.New("network down")
		}
		return false, "", nil
	})
	closed := 0
	closeSession := func(ctx context.Context, _ string) error {
		closed++
		_, err := checkout.Git(ctx, dir, nil, "checkout", "-q", "master")
		return err
	}
	out, err := endSession(t, needs, closeSession)
	if err != nil {
		t.Fatalf("a session closed before a failed remote deletion was refused: %v", err)
	}
	if closed != 1 {
		t.Fatalf("session closed %d times, want 1", closed)
	}
	want := englishText(t, clitext.SessionEndRemoteFailed, clitext.Params{clitext.ParamBranch: "feat"})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not report the remote branch left behind", out)
	}
}

func TestSessionEndSaysWhyGitCouldNotDeleteTheRemoteBranch(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	_, refused := checkout.Git(t.Context(), dir, nil, "rev-parse", "--verify", "missing")
	reason := checkout.Reason(refused)
	if reason == nil {
		t.Fatalf("control: git failed without an output: %v", refused)
	}
	needs := interceptGit(endNeeds(st), func(_ context.Context, args []string) (bool, string, error) {
		if slices.Contains(args, "--heads") {
			return true, head + "\trefs/heads/feat", nil
		}
		if slices.Contains(args, "--delete") {
			return true, "", refused
		}
		return false, "", nil
	})
	out, err := endSession(t, needs, masterCloser(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	want := englishText(t, clitext.SessionEndRemoteFailed, clitext.Params{clitext.ParamBranch: "feat"}) + ": " + reason.Error()
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not carry the reason git gives, want %q", out, want)
	}
}

func TestSessionEndKeepsTheBranchWhenTheWorktreeListFails(t *testing.T) {
	dir, st, head := mergedFeatureFixture(t)
	pushPullRequestHead(t, dir, head)
	needs := interceptGit(endNeeds(st), func(_ context.Context, args []string) (bool, string, error) {
		if slices.Contains(args, "worktree") {
			return true, "", errors.New("worktree list refused")
		}
		return false, "", nil
	})
	out, err := endSession(t, needs, masterCloser(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !localHasBranch(t, dir) {
		t.Fatal("local branch feat was deleted although the worktree list could not be read")
	}
	want := englishText(t, clitext.SessionEndLocalUnverified, clitext.Params{clitext.ParamBranch: "feat"})
	if !strings.Contains(out, want) {
		t.Fatalf("end output %q does not signal the kept branch", out)
	}
}

func TestSessionEndSaysThatTheHeadIsDetached(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	sessionforgetest.Git(t, dir, "checkout", "-q", "--detach")
	st := endState(t, filepath.Join(t.TempDir(), "state.json"), dir)
	if err := st.RecordPullRequest("alpha", forge.PullRequestRecord{Number: forgefake.Number, State: contracts.PullRequestMerged}); err != nil {
		t.Fatal(err)
	}
	want := englishText(t, clitext.SessionEndDetached, clitext.Params{clitext.ParamName: "alpha"})
	if _, err := endSession(t, endNeeds(st), nil); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("end on a detached HEAD = %v, want %q", err, want)
	}
}
