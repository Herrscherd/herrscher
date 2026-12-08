package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func branchesFixture(t *testing.T) (string, *state.State) {
	t.Helper()
	workspace := t.TempDir()
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "main", repo)
	commitFrame(t, repo, "v1\n")
	st := prState(t, repo, "")
	if err := st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	return workspace, st
}

func branchesRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addVerbs(reg, worktreeBranchesVerb(clitext.NewMessages(), fixedLanguage(i18n.English), st)); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runBranches(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	res, err := reg.Dispatch(t.Context(), append([]string{nsWorktree, verbWorktreeBranches}, args...))
	if err != nil {
		return "", err
	}
	return cli.Plain(res, nil)
}

func TestWorktreeBranchesListsCurrentDefaultAndCheckedOut(t *testing.T) {
	workspace, st := branchesFixture(t)
	managedWorktree(t, filepath.Join(workspace, "work"), "alpha")

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Project    string   `json:"project"`
		Current    string   `json:"current"`
		Default    string   `json:"default"`
		CheckedOut []string `json:"checkedOut"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	want := []string{"main", "session/ab12/alpha"}
	if view.Project != "work" || view.Current != "main" || view.Default != "main" || !slices.Equal(view.CheckedOut, want) {
		t.Fatalf("view = %+v", view)
	}
}

func TestWorktreeBranchesEmitsAnEmptyCheckedOutArrayNotNull(t *testing.T) {
	workspace, st := branchesFixture(t)
	gitIn(t.Context(), t, filepath.Join(workspace, "work"), "checkout", "-q", "--detach")

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if got := string(raw["checkedOut"]); got != "[]" {
		t.Fatalf("checkedOut = %s, want []", got)
	}
}

func TestWorktreeBranchesRefusesPathsAndInvalidNames(t *testing.T) {
	_, st := branchesFixture(t)
	reg := branchesRegistry(t, st)
	for _, project := range []string{"../work", "/etc", ".", "a/b", ".hidden"} {
		if out, err := runBranches(t, reg, "--project="+project, "--json"); err == nil {
			t.Fatalf("project %q accepted: %s", project, out)
		}
	}
}

func TestWorktreeBranchesRefusesASymlinkToARepositoryOutsideTheWorkspace(t *testing.T) {
	workspace, st := branchesFixture(t)
	outside := t.TempDir()
	gitIn(t.Context(), t, outside, "init", "-q", "-b", "secret", filepath.Join(outside, "external"))
	commitFrame(t, filepath.Join(outside, "external"), "leak\n")
	if err := os.Symlink(filepath.Join(outside, "external"), filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}

	out, err := runBranches(t, branchesRegistry(t, st), "--project=link", "--json")
	if err == nil {
		t.Fatalf("symlink to an external repository accepted, leaking branches: %s", out)
	}
	if strings.Contains(out, "secret") {
		t.Fatalf("external branch leaked: %s", out)
	}
}

func TestWorktreeBranchesRefusesAFolderThatIsNotARepository(t *testing.T) {
	workspace, st := branchesFixture(t)
	if err := os.MkdirAll(filepath.Join(workspace, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}

	if out, err := runBranches(t, branchesRegistry(t, st), "--project=plain", "--json"); err == nil {
		t.Fatalf("plain folder accepted: %s", out)
	}
}
