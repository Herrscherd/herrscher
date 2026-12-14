package host

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func writePushRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addVerbs(reg, sessionPushVerb(clitext.NewMessages(), fixedLanguage(i18n.English), st)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runSessionPush(t *testing.T, st *state.State) (sessionPushView, error) {
	t.Helper()
	res, err := writePushRegistry(t, st).Dispatch(t.Context(), []string{nsSession, "push", "--name=alpha"})
	if err != nil {
		return sessionPushView{}, err
	}
	out, err := cli.Plain(res, nil)
	if err != nil {
		t.Fatal(err)
	}
	var view sessionPushView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func branchOnBare(t *testing.T, bare, branch string) string {
	t.Helper()
	return gitOutput(t, bare, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
}

func newBranchWithCommit(t *testing.T, work, branch, content string) {
	t.Helper()
	gitIn(t.Context(), t, work, "checkout", "-q", "-b", branch)
	commitFrame(t, work, content)
}

func TestSessionPushSetsUpstreamOnFirstPushAndCountsWhatItSends(t *testing.T) {
	work, bare := gitFixture(t)
	newBranchWithCommit(t, work, "wip", "wip\n")
	st := alphaGitState(t, state.Session{Dir: work})

	first, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if first.Branch != "wip" || first.Upstream != originRemote+"/wip" || first.Pushed != 2 {
		t.Fatalf("first push = %+v, want wip, origin/wip, 2 commits (feat and wip are ahead of main)", first)
	}
	if branchOnBare(t, bare, "wip") == "" {
		t.Fatal("origin has no wip branch after the push")
	}
	second, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if second.Pushed != 0 {
		t.Fatalf("second push counted %d commits, want 0", second.Pushed)
	}
}

func TestSessionPushNeverPushesTheBaseBranch(t *testing.T) {
	work, bare := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "main")
	commitFrame(t, work, "on main\n")

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("push of main succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionPushBase); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if got := branchOnBare(t, bare, "main"); got == gitOutput(t, work, "rev-parse", "HEAD") {
		t.Fatal("origin main moved")
	}
}

func TestSessionPushRefusesARejectedFastForwardWithoutForcing(t *testing.T) {
	work, bare := gitFixture(t)
	newBranchWithCommit(t, work, "wip", "wip\n")
	if _, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work})); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(bare), "other")
	gitIn(t.Context(), t, filepath.Dir(bare), "clone", "-q", bare, other)
	gitIn(t.Context(), t, other, "checkout", "-q", "wip")
	commitFrame(t, other, "remote side\n")
	gitIn(t.Context(), t, other, "push", "-q", originRemote, "wip")
	remoteBefore := branchOnBare(t, bare, "wip")
	commitFrame(t, work, "local side\n")

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("non fast-forward push succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionPushRejected); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if got := branchOnBare(t, bare, "wip"); got != remoteBefore {
		t.Fatalf("origin wip moved from %s to %s", remoteBefore, got)
	}
}

func TestSessionPushRefusesWithoutAnOriginRemote(t *testing.T) {
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "remote", "remove", originRemote)

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("push without origin succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionPushNoOrigin); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}
