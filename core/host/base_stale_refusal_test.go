package host

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func markOriginHeadStale(t *testing.T, repo string) {
	t.Helper()
	gitIn(t.Context(), t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
}

func assertBaseStaleRefusal(t *testing.T, err error, name string) {
	t.Helper()
	assertLocalizedRefusal(t, err, clitext.WorktreeBaseStale, name)
}

func assertLocalizedRefusal(t *testing.T, err error, key clitext.Key, name string) {
	t.Helper()
	if err == nil {
		t.Fatalf("verb succeeded, want the %s refusal", key)
	}
	want, textErr := clitext.NewMessages().Text(i18n.English, key, clitext.Params{clitext.ParamName: name})
	if textErr != nil {
		t.Fatal(textErr)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal = %q, want the localized base_stale text %q", err.Error(), want)
	}
}

func TestSessionPushRefusesAnInferredBaseWhenOriginHeadIsStale(t *testing.T) {
	work, _ := gitFixture(t)
	newWipBranch(t, work)
	markOriginHeadStale(t, work)
	st := alphaGitState(t, state.Session{Dir: work})

	_, err := runSessionPush(t, st)
	assertBaseStaleRefusal(t, err, "alpha")
}

func TestSessionGitRefusesAnInferredBaseWhenOriginHeadIsStale(t *testing.T) {
	work, _ := gitFixture(t)
	markOriginHeadStale(t, work)
	st := alphaGitState(t, state.Session{Dir: work})

	_, err := runSessionGit(t, st)
	assertBaseStaleRefusal(t, err, "alpha")
}

func TestSessionChangesRefusesAnInferredBaseWhenOriginHeadIsStale(t *testing.T) {
	dir := changesFixtureRepo(t)
	markOriginHeadStale(t, dir)
	st := prState(t, dir, "")

	_, err := runChanges(t, changesRegistry(t, st), "--name=alpha", "--json")
	assertBaseStaleRefusal(t, err, "alpha")
}

func TestWorktreeBranchesRefusesWhenOriginHeadIsStale(t *testing.T) {
	workspace, st := branchesFixture(t)
	markOriginHeadStale(t, filepath.Join(workspace, "work"))

	_, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	assertBaseStaleRefusal(t, err, "work")
}

func TestWorktreeDeleteBranchRefusesWhenOriginHeadIsStale(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "merged")
	markOriginHeadStale(t, repo)

	err := deleteBranch(t, deleteBranchRegistry(t, st), "merged")
	assertBaseStaleRefusal(t, err, "merged")
	if gitOutput(t, repo, "branch", "--list", "merged") == "" {
		t.Fatal("branch deleted although its base is stale")
	}
}
