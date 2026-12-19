package host

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type prunedBranchesView struct {
	Truncated  bool `json:"truncated"`
	Candidates []struct {
		Name string `json:"name"`
	} `json:"candidates"`
	Deleted []string       `json:"deleted"`
	Kept    []prunedBranch `json:"kept"`
}

func decodePruneView(t *testing.T, out string) prunedBranchesView {
	t.Helper()
	var view prunedBranchesView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view
}

func TestPruneMergedIsRefusedToStewardsAndSessions(t *testing.T) {
	reg := realRegistry(t)
	path := []string{nsWorktree, verbWorktreePrune}
	refused := 0
	for _, holder := range goldenHolders() {
		if !strings.HasPrefix(holder.name, "agent") && !strings.HasPrefix(holder.name, "steward") {
			continue
		}
		refused++
		if got := goldenVerdict(reg, path, holder); !strings.HasPrefix(got, "refuse:") {
			t.Fatalf("prune-merged for %s = %s, want a refusal: a session never prunes", holder.name, got)
		}
	}
	if refused == 0 {
		t.Fatal("no session or steward holder was checked")
	}
}

func TestPruneMergedKeepsABranchAttachedInTheGapBeforeItsDelete(t *testing.T) {
	repo, _ := pruneFixture(t)
	candidate := pruneCandidate{Name: "merged", Commit: gitOut(t, repo, "rev-parse", "merged")}
	gap := filepath.Join(t.TempDir(), "gap")
	gitIn(t.Context(), t, repo, "worktree", "add", gap, "merged")
	moved, err := pruneDelete(t.Context(), repo, candidate)
	if err != nil || moved {
		t.Fatalf("delete answered moved=%v, err=%v", moved, err)
	}
	reason, err := pruneSettle(t.Context(), repo, candidate)
	if err != nil || reason != keptCheckedOut {
		t.Fatalf("settle answered %q, %v; want merged kept as checked out", reason, err)
	}
	if !hasLocalBranch(t, repo, "merged") {
		t.Fatal("the branch checked out in the gap was not restored, leaving its worktree without a branch")
	}
	if head := gitOut(t, gap, "rev-parse", "--abbrev-ref", "HEAD"); head != "merged" {
		t.Fatalf("the worktree in the gap has HEAD %q, want merged", head)
	}
}

func TestPruneGapCommitSurvivesTheSettle(t *testing.T) {
	repo, _ := pruneFixture(t)
	candidate := pruneCandidate{Name: "merged", Commit: gitOut(t, repo, "rev-parse", "merged")}
	gap := filepath.Join(t.TempDir(), "gap")
	gitIn(t.Context(), t, repo, "worktree", "add", gap, "merged")
	if moved, err := pruneDelete(t.Context(), repo, candidate); err != nil || moved {
		t.Fatalf("delete answered moved=%v, err=%v", moved, err)
	}
	gitIn(t.Context(), t, gap, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "made in the gap")
	gapCommit := gitOut(t, repo, "rev-parse", "refs/heads/merged")
	if gapCommit == candidate.Commit {
		t.Fatal("the commit made in the gap did not move the branch")
	}
	reason, err := pruneSettle(t.Context(), repo, candidate)
	if err != nil || reason != keptCheckedOut {
		t.Fatalf("settle answered %q, %v; want merged kept as checked out", reason, err)
	}
	if got := gitOut(t, repo, "rev-parse", "refs/heads/merged"); got != gapCommit {
		t.Fatalf("refs/heads/merged = %s after the settle, want the commit made in the gap %s: that commit is no longer reachable", got, gapCommit)
	}
}

func TestWorktreeBranchesNamesOnlyTheSessionsOfTheListedRepository(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	other := filepath.Join(workspace, "other")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "main", other)
	commitFrame(t, other, "elsewhere\n")
	gitIn(t.Context(), t, other, "branch", "feat")
	gitIn(t.Context(), t, repo, "branch", "feat")
	heldElsewhere := filepath.Join(t.TempDir(), "held")
	gitIn(t.Context(), t, other, "worktree", "add", heldElsewhere, "feat")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "elsewhere", ChannelID: "chan-elsewhere", Worktree: heldElsewhere}, nil); err != nil {
		t.Fatal(err)
	}

	out, err := runBranches(t, branchesRegistry(t, st), "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view inventoryBranchesView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	for _, branch := range view.Local {
		if branch.Name == "feat" && branch.Session != nil {
			t.Fatalf("feat of work is attributed to session %q, which lives in another repository", *branch.Session)
		}
	}
}

func TestWorktreePruneMergedRefusesToDeleteFromATruncatedListing(t *testing.T) {
	repo, st := pruneFixture(t)
	reg := branchesRegistry(t, st)
	var script strings.Builder
	head := gitOut(t, repo, "rev-parse", "main")
	for index := range 501 {
		fmt.Fprintf(&script, "create refs/heads/bulk-%03d %s\n", index, head)
	}
	update := gitenv.Command(t.Context(), "-C", repo, "update-ref", "--stdin")
	update.Stdin = strings.NewReader(script.String())
	if out, err := update.CombinedOutput(); err != nil {
		t.Fatalf("update-ref: %v\n%s", err, out)
	}

	dry, err := runPrune(t, reg, "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, _, _ := decodePrune(t, dry)
	if !decodePruneView(t, dry).Truncated {
		t.Fatal("the dry run is not marked truncated with 505 branches")
	}
	out, err := runPrune(t, reg, "--project=work", "--confirm="+fingerprint, "--json")
	if err == nil || !strings.Contains(err.Error(), "longer than the listing bound") {
		t.Fatalf("confirmed prune of a truncated listing answered %q, %v; want a refusal naming the bound", out, err)
	}
	if !hasLocalBranch(t, repo, "merged") {
		t.Fatal("a refused prune deleted a branch")
	}
}

func TestWorktreeListSkipsAProjectRepositoryItCannotScan(t *testing.T) {
	workspace, st := branchesFixture(t)
	repo := filepath.Join(workspace, "work")
	if err := st.AddProject(state.Project{Name: "work", Repos: []string{"work"}}); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(workspace, "broken")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "main", broken)
	commitFrame(t, broken, "broken\n")
	if err := os.MkdirAll(filepath.Join(broken, ".herrscher-sessions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, ".herrscher-sessions", worktreeListInstance), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProject(state.Project{Name: "broken", Repos: []string{"broken"}}); err != nil {
		t.Fatal(err)
	}
	healthy := managedWorktree(t, repo, "alpha")

	listed := listWorktreesOutput(t, worktreeRegistry(t, st))
	for _, entry := range listed {
		if entry.Path == healthy {
			return
		}
	}
	t.Fatalf("worktree list %+v lost the healthy worktree %s because one project repository is unreadable", listed, healthy)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}
