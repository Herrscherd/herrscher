package host

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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
	if err := registerVerbs(reg, mustCmd(worktreeBranchesVerb(clitext.NewMessages(), fixedLanguage(i18n.English), st))); err != nil {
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

func TestWorktreeBranchesDescribesEachLocalBranchAgainstTheBase(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "checkout", "-q", "-b", "feat")
	commitFrame(t, repo, "v2\n")
	gitIn(t.Context(), t, repo, "checkout", "-q", "main")

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Local []struct {
			Name       string `json:"name"`
			CheckedOut bool   `json:"checkedOut"`
			Ahead      *int   `json:"ahead"`
			Behind     *int   `json:"behind"`
			Merged     *bool  `json:"merged"`
		} `json:"local"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(view.Local) != 2 || view.Local[0].Name != "feat" || view.Local[1].Name != "main" {
		t.Fatalf("local = %+v, want feat then main", view.Local)
	}
	feat, mainBranch := view.Local[0], view.Local[1]
	if feat.Ahead == nil || *feat.Ahead != 1 || feat.Behind == nil || *feat.Behind != 0 || feat.Merged == nil || *feat.Merged || feat.CheckedOut {
		t.Fatalf("feat = %+v, want one commit ahead, not merged, not checked out", feat)
	}
	if mainBranch.Ahead == nil || *mainBranch.Ahead != 0 || mainBranch.Merged == nil || !*mainBranch.Merged || !mainBranch.CheckedOut {
		t.Fatalf("main = %+v, want merged in its own base and checked out", mainBranch)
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

	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=link", "--json")
}

func requireOutsideRefusal(t *testing.T, reg *cli.Registry, args ...string) {
	t.Helper()
	out, err := runBranches(t, reg, args...)
	if err == nil {
		t.Fatalf("accepted a path outside the workspace: %s", out)
	}
	if !strings.Contains(err.Error(), "outside the workspace") {
		t.Fatalf("refusal does not name the outside-workspace cause: %v", err)
	}
}

func TestWorktreeBranchesRefusesASiblingSharingTheWorkspacePrefix(t *testing.T) {
	workspace, st := branchesFixture(t)
	sibling := workspace + "-evil"
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "secret", sibling)
	commitFrame(t, sibling, "leak\n")
	if err := os.Symlink(sibling, filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}
	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=link", "--json")
}

func TestWorktreeBranchesAcceptsAWorkspaceReachedThroughASymlink(t *testing.T) {
	workspace, st := branchesFixture(t)
	alias := workspace + "-alias"
	if err := os.Symlink(workspace, alias); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace(alias); err != nil {
		t.Fatal(err)
	}
	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatalf("repository refused through a symlinked workspace: %v: %s", err, out)
	}
}

func TestWorktreeBranchesRefusesARepoFlagSymlinkOutsideTheWorkspace(t *testing.T) {
	workspace, st := branchesFixture(t)
	outside := t.TempDir()
	gitIn(t.Context(), t, outside, "init", "-q", "-b", "secret", filepath.Join(outside, "external"))
	commitFrame(t, filepath.Join(outside, "external"), "leak\n")
	if err := os.Symlink(filepath.Join(outside, "external"), filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}
	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=work", "--repo=link", "--json")
}

func TestWorktreeBranchesRefusesASymlinkToTheParentOfTheWorkspace(t *testing.T) {
	workspace, st := branchesFixture(t)
	parent := filepath.Dir(workspace)
	gitIn(t.Context(), t, parent, "init", "-q", "-b", "parentsecret")
	gitIn(t.Context(), t, parent, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "up")
	if err := os.Symlink(parent, filepath.Join(workspace, "link")); err != nil {
		t.Fatal(err)
	}
	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=link", "--json")
}

func TestWorktreeBranchesRefusesAGitSymlinkToAnExternalRepository(t *testing.T) {
	workspace, st := branchesFixture(t)
	outside := t.TempDir()
	gitIn(t.Context(), t, outside, "init", "-q", "-b", "secret", filepath.Join(outside, "external"))
	commitFrame(t, filepath.Join(outside, "external"), "leak\n")
	planted := filepath.Join(workspace, "planted")
	if err := os.MkdirAll(planted, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "external", ".git"), filepath.Join(planted, ".git")); err != nil {
		t.Fatal(err)
	}
	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=planted", "--json")
}

func TestWorktreeBranchesRefusesAGitFilePointingOutsideTheWorkspace(t *testing.T) {
	workspace, st := branchesFixture(t)
	outside := t.TempDir()
	gitIn(t.Context(), t, outside, "init", "-q", "-b", "secret", filepath.Join(outside, "external"))
	commitFrame(t, filepath.Join(outside, "external"), "leak\n")
	planted := filepath.Join(workspace, "planted")
	if err := os.MkdirAll(planted, 0o755); err != nil {
		t.Fatal(err)
	}
	gitFile := "gitdir: " + filepath.Join(outside, "external", ".git") + "\n"
	if err := os.WriteFile(filepath.Join(planted, ".git"), []byte(gitFile), 0o644); err != nil {
		t.Fatal(err)
	}
	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=planted", "--json")
}

func TestWorktreeBranchesRefusesAWorktreeOfTheWorkspaceReachedFromOutside(t *testing.T) {
	workspace, st := branchesFixture(t)
	outsideWorktree := filepath.Join(t.TempDir(), "wt")
	gitIn(t.Context(), t, filepath.Join(workspace, "work"), "worktree", "add", "-q", "-b", "wt-outside", outsideWorktree)
	if err := os.Symlink(outsideWorktree, filepath.Join(workspace, "alias")); err != nil {
		t.Fatal(err)
	}
	requireOutsideRefusal(t, branchesRegistry(t, st), "--project=alias", "--json")
}

func TestWorktreeBranchesRefusesCleanlyWhenGitIsTooOldForPathFormat(t *testing.T) {
	_, st := branchesFixture(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nfor arg in \"$@\"; do\n  case \"$arg\" in\n    --path-format*) echo 'unknown option: --path-format' >&2; exit 129;;\n  esac\ndone\nexec " + realGit + " \"$@\"\n"
	err = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err == nil {
		t.Fatalf("accepted a repository whose git directory cannot be resolved: %s", out)
	}
	if !strings.Contains(err.Error(), "not a git repository of the workspace") {
		t.Fatalf("refusal is not the clean not-a-repository one: %v", err)
	}
}

func TestWorktreeBranchesAcceptsALinkedWorktreeOfTheWorkspace(t *testing.T) {
	workspace, st := branchesFixture(t)
	gitIn(t.Context(), t, filepath.Join(workspace, "work"), "worktree", "add", "-q", "-b", "wt-inside", filepath.Join(workspace, "wt"))
	out, err := runBranches(t, branchesRegistry(t, st), "--project=wt", "--json")
	if err != nil {
		t.Fatalf("linked worktree of the workspace refused: %v: %s", err, out)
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

type localBranchJSON struct {
	Name       string `json:"name"`
	LastCommit int64  `json:"lastCommit"`
	CheckedOut bool   `json:"checkedOut"`
	Ahead      *int   `json:"ahead"`
	Behind     *int   `json:"behind"`
	Merged     *bool  `json:"merged"`
}

func localBranchesOf(t *testing.T, st *state.State) []localBranchJSON {
	t.Helper()
	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Local []localBranchJSON `json:"local"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.Local
}

func TestWorktreeBranchesReportsTheLastCommitTimeOfEachBranch(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "checkout", "-q", "-b", "feat")
	commitFrame(t, repo, "v2\n")
	gitIn(t.Context(), t, repo, "checkout", "-q", "main")

	want := strings.TrimSpace(gitOutput(t, repo, "log", "-1", "--format=%ct", "feat"))
	feat := localBranchesOf(t, st)[0]
	if feat.Name != "feat" || strconv.FormatInt(feat.LastCommit, 10) != want {
		t.Fatalf("feat = %+v, want lastCommit %s", feat, want)
	}
}

func TestWorktreeBranchesCountsCommitsTheBaseGainedAfterTheBranch(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "feat")
	commitFrame(t, repo, "v2\n")

	feat := findLocalBranchJSON(t, localBranchesOf(t, st), "feat")
	if feat.Behind == nil || *feat.Behind != 1 || feat.Ahead == nil || *feat.Ahead != 0 || feat.Merged == nil || !*feat.Merged {
		t.Fatalf("feat = %+v, want behind 1, ahead 0, merged", feat)
	}
}

func TestWorktreeBranchesWithoutAnyBaseKeepsLocalAsAnArray(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "-m", "main", "trunk")
	gitIn(t.Context(), t, repo, "checkout", "-q", "-b", "feat")
	commitFrame(t, repo, "v2\n")

	local := localBranchesOf(t, st)
	if local == nil || len(local) != 2 {
		t.Fatalf("local = %+v, want two branches", local)
	}
	for _, b := range local {
		if b.Ahead != nil || b.Behind != nil || b.Merged != nil {
			t.Fatalf("%s = %+v, want null distance without a base", b.Name, b)
		}
	}
}

func findLocalBranchJSON(t *testing.T, local []localBranchJSON, name string) localBranchJSON {
	t.Helper()
	for _, b := range local {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("branch %s missing from %+v", name, local)
	return localBranchJSON{}
}
