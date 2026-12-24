package worktree

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

const generatedBranches = 510

func (w *workshop) branches(t *testing.T) Branches {
	t.Helper()
	branches, err := w.inventory().Branches(t.Context(), Target{Project: "work"})
	if err != nil {
		t.Fatal(err)
	}
	return branches
}

func localBranch(t *testing.T, branches Branches, name string) Branch {
	t.Helper()
	for _, branch := range branches.Local {
		if branch.Local.Name == name {
			return branch
		}
	}
	t.Fatalf("no local branch %s in %+v", name, branches.Local)
	return Branch{}
}

func generateBranches(t *testing.T, repo string) []string {
	t.Helper()
	var script strings.Builder
	names := make([]string, 0, generatedBranches)
	for index := range generatedBranches {
		name := fmt.Sprintf("bulk/b%03d", index)
		names = append(names, name)
		fmt.Fprintf(&script, "create refs/heads/%s main\n", name)
	}
	update := gitenv.Command(t.Context(), "-C", repo, "update-ref", "--stdin")
	update.Stdin = strings.NewReader(script.String())
	if out, err := update.CombinedOutput(); err != nil {
		t.Fatalf("update-ref: %v\n%s", err, out)
	}
	return names
}

func TestBranchesReportsTheCurrentTheDefaultAndTheCheckedOutOnes(t *testing.T) {
	shop := newWorkshop(t)
	shop.addFreeWorktree(t, "alpha")

	branches := shop.branches(t)
	if branches.Current != "main" || branches.Default != "main" {
		t.Fatalf("current %q, default %q, want main for both", branches.Current, branches.Default)
	}
	if want := []string{"main", sessionBranchOf("alpha")}; !slices.Equal(branches.CheckedOut, want) {
		t.Fatalf("checked out = %v, want %v", branches.CheckedOut, want)
	}
}

func TestBranchesComparesEachLocalBranchWithTheDefaultOne(t *testing.T) {
	shop := newWorkshop(t)
	gitenvtest.Git(t, shop.repo, "branch", "late")
	commitEmpty(t, shop.repo, "second")
	shop.addUnmergedBranch(t, "feat")

	branches := shop.branches(t)
	for name, want := range map[string]struct {
		ahead, behind      int
		merged, checkedOut bool
	}{
		"feat": {ahead: 1},
		"late": {behind: 1, merged: true},
		"main": {merged: true, checkedOut: true},
	} {
		got := localBranch(t, branches, name)
		if !got.Local.Compared || got.Local.Ahead != want.ahead || got.Local.Behind != want.behind || got.Local.IsMerged() != want.merged || got.CheckedOut != want.checkedOut {
			t.Errorf("%s = %+v, want %+v", name, got, want)
		}
		if commit := gitenvtest.Git(t, shop.repo, "log", "-1", "--format=%ct", name); strconv.FormatInt(got.Local.LastCommit, 10) != commit {
			t.Errorf("%s last commit = %d, want %s", name, got.Local.LastCommit, commit)
		}
	}
}

func TestBranchesComparesNothingWithoutADefaultBranch(t *testing.T) {
	shop := newWorkshop(t)
	gitenvtest.Git(t, shop.repo, "branch", "-m", "main", "trunk")
	gitenvtest.Git(t, shop.repo, "branch", "feat")

	branches := shop.branches(t)
	if branches.Default != "" || len(branches.Local) != 2 {
		t.Fatalf("branches = %+v, want two local ones and no default", branches)
	}
	for _, branch := range branches.Local {
		if branch.Local.Compared {
			t.Fatalf("%s compared without a default branch: %+v", branch.Local.Name, branch.Local)
		}
	}
}

func TestBranchesRefusesAStaleDefaultBranch(t *testing.T) {
	shop := newWorkshop(t)
	loseDefaultBranch(t, shop.repo)

	_, err := shop.inventory().Branches(t.Context(), Target{Project: "work"})
	requireRefusal(t, err, RefusedStaleBase, "work")
}

func TestBranchesNamesTheSessionWorkingOnABranch(t *testing.T) {
	shop := newWorkshop(t)
	shop.addOccupiedWorktree(t, "alpha")
	shop.addFreeWorktree(t, "free")
	archived := shop.addFreeWorktree(t, "archived")
	shop.occupants = append(shop.occupants, Occupant{Session: "archived", Path: archived, Archived: true}, Occupant{Session: "homeless"})

	branches := shop.branches(t)
	for branch, session := range map[string]string{
		sessionBranchOf("alpha"):    "alpha",
		sessionBranchOf("free"):     "",
		sessionBranchOf("archived"): "",
		"main":                      "",
	} {
		if got := localBranch(t, branches, branch).Session; got != session {
			t.Errorf("session of %s = %q, want %q", branch, got, session)
		}
	}
}

func TestBranchesIgnoresTheSessionsOfAnotherRepository(t *testing.T) {
	shop := newWorkshop(t)
	other := shop.addRepository(t, "other", "main")
	gitenvtest.Git(t, shop.repo, "branch", "feat")
	elsewhere := filepath.Join(t.TempDir(), "held")
	gitenvtest.Git(t, other, "worktree", "add", "-q", "-b", "feat", elsewhere)
	shop.occupy("elsewhere", elsewhere)

	if got := localBranch(t, shop.branches(t), "feat").Session; got != "" {
		t.Fatalf("feat of work is held by %q, a session of another repository", got)
	}
}

func TestBranchesListsTheRemoteOnes(t *testing.T) {
	shop := newWorkshop(t)
	bare := filepath.Join(shop.root, "origin.git")
	gitenvtest.Git(t, shop.root, "init", "-q", "--bare", bare)
	gitenvtest.Git(t, shop.repo, "remote", "add", "origin", bare)
	gitenvtest.Git(t, shop.repo, "push", "-q", "origin", "main")

	remote := shop.branches(t).Remote
	if len(remote) != 1 || remote[0].Name != "origin/main" || !remote[0].IsMerged() {
		t.Fatalf("remote = %+v, want origin/main merged", remote)
	}
}

func TestAttachChecksABranchOutInAFreeWorktree(t *testing.T) {
	shop := newWorkshop(t)
	shop.projects = []Project{{Name: "work"}}
	gitenvtest.Git(t, shop.repo, "branch", "team/feat")

	checkout, err := shop.inventory().Attach(t.Context(), Target{Project: "work"}, "team/feat")
	if err != nil {
		t.Fatal(err)
	}
	if want := shop.sessionPath("team-feat"); checkout.Path != want {
		t.Fatalf("attached at %s, want %s", checkout.Path, want)
	}
	if _, err := os.Stat(filepath.Join(checkout.Path, ".git")); err != nil {
		t.Fatal(err)
	}
	if got := shop.worktreeAt(t, checkout.Path); got.Session != "" || got.Branch != "team/feat" {
		t.Fatalf("listed %+v, want team/feat with no session", got)
	}
}

func TestAttachRefusesAnUnknownBranchAndAnInvalidName(t *testing.T) {
	shop := newWorkshop(t)
	for branch, refusal := range map[string]Refusal{"ghost": RefusedUnknownBranch, "-x": RefusedBranchName} {
		_, err := shop.inventory().Attach(t.Context(), Target{Project: "work"}, branch)
		requireRefusal(t, err, refusal, branch)
	}
}

func TestDeleteBranchDeletesAMergedBranch(t *testing.T) {
	shop := newWorkshop(t)
	gitenvtest.Git(t, shop.repo, "branch", "merged")

	if err := shop.inventory().DeleteBranch(t.Context(), Target{Project: "work"}, "merged"); err != nil {
		t.Fatal(err)
	}
	if hasBranch(t, shop.repo, "merged") {
		t.Fatal("the merged branch is still there")
	}
}

func TestDeleteBranchKeepsABranchThatCannotGo(t *testing.T) {
	shop := newWorkshop(t)
	shop.addUnmergedBranch(t, "feat")
	shop.addFreeWorktree(t, "alpha")
	for branch, refusal := range map[string]Refusal{
		"feat":                   RefusedNotMerged,
		"main":                   RefusedCheckedOut,
		sessionBranchOf("alpha"): RefusedCheckedOut,
	} {
		requireRefusal(t, shop.inventory().DeleteBranch(t.Context(), Target{Project: "work"}, branch), refusal, branch)
		if !hasBranch(t, shop.repo, branch) {
			t.Errorf("%s was refused and deleted", branch)
		}
	}
}

func TestDeleteBranchRefusesANameThatIsNoLocalBranch(t *testing.T) {
	shop := newWorkshop(t)
	for branch, refusal := range map[string]Refusal{
		"alpha@{0}": RefusedBranchName,
		"alpha~1":   RefusedBranchName,
		"HEAD":      RefusedBranchName,
		"ghost":     RefusedUnknownBranch,
	} {
		requireRefusal(t, shop.inventory().DeleteBranch(t.Context(), Target{Project: "work"}, branch), refusal, branch)
	}
}

func TestDeleteBranchKeepsEverythingWithoutAUsableDefaultBranch(t *testing.T) {
	for name, broken := range map[string]struct {
		lose    func(t *testing.T, repo string)
		refusal Refusal
	}{
		"none": {
			lose:    func(t *testing.T, repo string) { t.Helper(); gitenvtest.Git(t, repo, "branch", "-m", "main", "trunk") },
			refusal: RefusedNoBase,
		},
		"stale": {lose: loseDefaultBranch, refusal: RefusedStaleBase},
	} {
		t.Run(name, func(t *testing.T) {
			shop := newWorkshop(t)
			gitenvtest.Git(t, shop.repo, "branch", "merged")
			broken.lose(t, shop.repo)

			requireRefusal(t, shop.inventory().DeleteBranch(t.Context(), Target{Project: "work"}, "merged"), broken.refusal, "merged")
			if !hasBranch(t, shop.repo, "merged") {
				t.Fatal("the branch was deleted with nothing to compare it with")
			}
		})
	}
}

func TestDeleteBranchDeletesABranchTheListingCutsOff(t *testing.T) {
	shop := newWorkshop(t)
	names := generateBranches(t, shop.repo)
	branches := shop.branches(t)
	if !branches.LocalTruncated {
		t.Fatal("the listing is complete, so it cuts no branch off")
	}
	unlisted := slices.IndexFunc(names, func(name string) bool {
		return !slices.ContainsFunc(branches.Local, func(branch Branch) bool { return branch.Local.Name == name })
	})
	if unlisted < 0 {
		t.Fatal("every generated branch is listed")
	}

	if err := shop.inventory().DeleteBranch(t.Context(), Target{Project: "work"}, names[unlisted]); err != nil {
		t.Fatal(err)
	}
	if _, found, err := sessiondiff.BranchDistance(t.Context(), shop.repo, "main", names[unlisted]); err != nil || found {
		t.Fatalf("%s still there: found=%v err=%v", names[unlisted], found, err)
	}
}
