package host

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func deleteBranchRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addVerbs(reg, worktreeDeleteBranchVerb(clitext.NewMessages(), fixedLanguage(i18n.English), st)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func deleteBranch(t *testing.T, reg *cli.Registry, branch string) error {
	t.Helper()
	_, err := reg.Dispatch(t.Context(), []string{nsWorktree, verbWorktreeDeleteBranch, "--project=work", "--branch=" + branch})
	return err
}

func localBranchNames(t *testing.T, st *state.State) []string {
	t.Helper()
	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Local []struct {
			Name string `json:"name"`
		} `json:"local"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	names := []string{}
	for _, branch := range view.Local {
		names = append(names, branch.Name)
	}
	return names
}

func TestWorktreeDeleteBranchRemovesAMergedBranch(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "merged")

	if err := deleteBranch(t, deleteBranchRegistry(t, st), "merged"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(localBranchNames(t, st), "merged") {
		t.Fatal("merged branch still exists after deletion")
	}
}

func TestWorktreeDeleteBranchRefusesANotMergedBranch(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "checkout", "-q", "-b", "feat")
	commitFrame(t, repo, "v2\n")
	gitIn(t.Context(), t, repo, "checkout", "-q", "main")

	if err := deleteBranch(t, deleteBranchRegistry(t, st), "feat"); err == nil {
		t.Fatal("a branch with commits outside the base was deleted")
	}
	if !slices.Contains(localBranchNames(t, st), "feat") {
		t.Fatal("refused branch disappeared")
	}
}

func TestWorktreeDeleteBranchRefusesABranchCheckedOutInAWorktree(t *testing.T) {
	workspace, st := branchesFixture(t)
	managedWorktree(t, filepath.Join(workspace, "work"), "alpha")

	if err := deleteBranch(t, deleteBranchRegistry(t, st), "session/ab12/alpha"); err == nil {
		t.Fatal("a branch checked out in a worktree was deleted")
	}
	if !slices.Contains(localBranchNames(t, st), "session/ab12/alpha") {
		t.Fatal("checked-out branch disappeared")
	}
}

func TestWorktreeDeleteBranchRefusesANameThatIsNotAValidRef(t *testing.T) {
	workspace, _ := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	for _, name := range []string{"alpha@{0}", "alpha~1"} {
		key, err := deleteMergedBranch(t.Context(), repo, name)
		if err != nil || key != clitext.WorktreeDeleteBranchBadName {
			t.Fatalf("deleteMergedBranch(%q) = %q, %v, want %q", name, key, err, clitext.WorktreeDeleteBranchBadName)
		}
	}
}

func TestWorktreeDeleteBranchRefusesWhenNoBaseIsKnown(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "merged")
	gitIn(t.Context(), t, repo, "branch", "-m", "main", "trunk")

	key, err := deleteMergedBranch(t.Context(), repo, "merged")
	if err != nil || key != clitext.WorktreeDeleteBranchNoBase {
		t.Fatalf("deleteMergedBranch = %q, %v, want %q", key, err, clitext.WorktreeDeleteBranchNoBase)
	}
	if !slices.Contains(localBranchNames(t, st), "merged") {
		t.Fatal("branch deleted without any known base")
	}
}

func TestWorktreeDeleteBranchRefusesWhenOriginHeadNamesNoCommit(t *testing.T) {
	workspace, _ := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "merged")
	gitIn(t.Context(), t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")

	key, err := deleteMergedBranch(t.Context(), repo, "merged")
	if err != nil || key != clitext.WorktreeBaseStale {
		t.Fatalf("deleteMergedBranch = %q, %v, want %q", key, err, clitext.WorktreeBaseStale)
	}
}

func TestWorktreeDeleteBranchRefusesTheBranchOfTheMainCheckout(t *testing.T) {
	workspace, _ := branchesFixture(t)
	repo := filepath.Join(workspace, "work")

	key, err := deleteMergedBranch(t.Context(), repo, "main")
	if err != nil || key != clitext.WorktreeDeleteBranchCheckedOut {
		t.Fatalf("deleteMergedBranch(main) = %q, %v, want %q", key, err, clitext.WorktreeDeleteBranchCheckedOut)
	}
}
