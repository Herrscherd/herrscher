package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type inventoryBranchesView struct {
	Local []struct {
		Name    string  `json:"name"`
		Session *string `json:"session"`
	} `json:"local"`
	Remote []struct {
		Name   string `json:"name"`
		Merged *bool  `json:"merged"`
	} `json:"remote"`
}

func runAttach(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	res, err := reg.Dispatch(t.Context(), append([]string{nsWorktree, verbWorktreeAttach}, args...))
	if err != nil {
		return "", err
	}
	return cli.Plain(res, nil)
}

func runPrune(t *testing.T, reg *cli.Registry, args ...string) (string, error) {
	t.Helper()
	res, err := reg.Dispatch(t.Context(), append([]string{nsWorktree, verbWorktreePrune}, args...))
	if err != nil {
		return "", err
	}
	return cli.Plain(res, nil)
}

func hasLocalBranch(t *testing.T, repo, name string) bool {
	t.Helper()
	return gitenv.Command(t.Context(), "-C", repo, "show-ref", "--verify", "--quiet", "refs/heads/"+name).Run() == nil
}

func TestWorktreeBranchesNamesTheSessionHoldingABranchAndListsRemoteBranches(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	path := managedWorktree(t, repo, "alpha")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "holder", ChannelID: "chan-holder", Worktree: path}, nil); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(workspace, "origin.git")
	gitIn(t.Context(), t, workspace, "init", "-q", "--bare", bare)
	gitIn(t.Context(), t, repo, "remote", "add", "origin", bare)
	gitIn(t.Context(), t, repo, "push", "-q", "origin", "main")

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view inventoryBranchesView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	holder := ""
	for _, branch := range view.Local {
		if branch.Name == "session/ab12/alpha" && branch.Session != nil {
			holder = *branch.Session
		}
	}
	if holder != "holder" {
		t.Fatalf("local = %+v, want session/ab12/alpha held by session holder", view.Local)
	}
	if len(view.Remote) != 1 || view.Remote[0].Name != "origin/main" || view.Remote[0].Merged == nil || !*view.Remote[0].Merged {
		t.Fatalf("remote = %+v, want origin/main merged into main", view.Remote)
	}
}

func TestWorktreeBranchesEmitsAnEmptyRemoteArrayNotNull(t *testing.T) {
	_, st := branchesFixture(t)

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if got := string(raw["remote"]); got != "[]" {
		t.Fatalf("remote = %s, want []", got)
	}
}

func TestWorktreeAttachChecksOutAnExistingBranchWithNoSession(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "feat")
	if err := st.AddProject(state.Project{Name: "work", Repos: []string{"work"}}); err != nil {
		t.Fatal(err)
	}
	reg := branchesRegistry(t, st)

	out, err := runAttach(t, reg, "--project=work", "--branch=feat", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Branch string `json:"branch"`
		Path   string `json:"path"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	want := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, "feat")
	if view.Branch != "feat" || view.Path != want {
		t.Fatalf("attach answered %+v, want branch feat at %s", view, want)
	}
	if _, err := os.Stat(filepath.Join(want, ".git")); err != nil {
		t.Fatalf("no worktree was created at %s: %v", want, err)
	}
	listed := listWorktreesOutput(t, reg)
	for _, entry := range listed {
		if entry.Path == want {
			if entry.Session != nil || entry.Branch != "feat" {
				t.Fatalf("listed %+v, want the attached worktree with no session on feat", entry)
			}
			return
		}
	}
	t.Fatalf("worktree list %+v does not show the attached worktree %s", listed, want)
}

func TestWorktreeAttachRefusesAnUnknownBranchAndAnInvalidName(t *testing.T) {
	_, st := branchesFixture(t)
	reg := branchesRegistry(t, st)

	if out, err := runAttach(t, reg, "--project=work", "--branch=ghost", "--json"); err == nil || !strings.Contains(err.Error(), "is not a local branch") {
		t.Fatalf("attach of an unknown branch answered %q, %v", out, err)
	}
	if out, err := runAttach(t, reg, "--project=work", "--branch=-x", "--json"); err == nil || !strings.Contains(err.Error(), "is not valid") {
		t.Fatalf("attach of a flag-like name answered %q, %v", out, err)
	}
}

func pruneFixture(t *testing.T) (string, *state.State) {
	t.Helper()
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, repo, "branch", "merged")
	gitIn(t.Context(), t, repo, "checkout", "-q", "-b", "unmerged")
	commitFrame(t, repo, "v2\n")
	managedWorktree(t, repo, "alpha")
	return repo, st
}

func decodePrune(t *testing.T, out string) (string, []string, []string) {
	t.Helper()
	var view struct {
		Fingerprint string `json:"fingerprint"`
		Candidates  []struct {
			Name string `json:"name"`
		} `json:"candidates"`
		Deleted []string `json:"deleted"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	var candidates []string
	for _, candidate := range view.Candidates {
		candidates = append(candidates, candidate.Name)
	}
	return view.Fingerprint, candidates, view.Deleted
}

func TestWorktreePruneMergedListsWithoutDeletingUntilConfirmed(t *testing.T) {
	repo, st := pruneFixture(t)
	reg := branchesRegistry(t, st)

	out, err := runPrune(t, reg, "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, candidates, deleted := decodePrune(t, out)
	if fingerprint == "" || len(candidates) != 1 || candidates[0] != "merged" || len(deleted) != 0 {
		t.Fatalf("dry run answered fingerprint %q, candidates %v, deleted %v; want only merged listed", fingerprint, candidates, deleted)
	}
	if !hasLocalBranch(t, repo, "merged") {
		t.Fatal("the dry run deleted a branch")
	}
}

func TestWorktreePruneMergedDeletesOnlyTheConfirmedMergedBranches(t *testing.T) {
	repo, st := pruneFixture(t)
	reg := branchesRegistry(t, st)
	dry, err := runPrune(t, reg, "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, _, _ := decodePrune(t, dry)

	out, err := runPrune(t, reg, "--project=work", "--confirm="+fingerprint, "--json")
	if err != nil {
		t.Fatal(err)
	}
	_, _, deleted := decodePrune(t, out)
	if len(deleted) != 1 || deleted[0] != "merged" {
		t.Fatalf("deleted = %v, want [merged]", deleted)
	}
	if hasLocalBranch(t, repo, "merged") {
		t.Fatal("the confirmed merged branch still exists")
	}
	for _, kept := range []string{"main", "unmerged", "session/ab12/alpha"} {
		if !hasLocalBranch(t, repo, kept) {
			t.Fatalf("branch %s was deleted, it must be kept", kept)
		}
	}
}

func TestWorktreePruneMergedRefusesAStaleConfirmation(t *testing.T) {
	repo, st := pruneFixture(t)
	reg := branchesRegistry(t, st)

	out, err := runPrune(t, reg, "--project=work", "--confirm=0000", "--json")
	if err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("stale confirmation answered %q, %v; want a refusal naming the fingerprint", out, err)
	}
	if !hasLocalBranch(t, repo, "merged") {
		t.Fatal("a refused confirmation deleted a branch")
	}
}
