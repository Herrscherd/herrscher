package worktree

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

const shortDelay = 50 * time.Millisecond

func (w *workshop) worktrees(t *testing.T) []Worktree {
	t.Helper()
	worktrees, err := w.inventory().Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return worktrees
}

func (w *workshop) worktreeAt(t *testing.T, path string) Worktree {
	t.Helper()
	return worktreeIn(t, w.worktrees(t), path)
}

func worktreeIn(t *testing.T, worktrees []Worktree, path string) Worktree {
	t.Helper()
	index := slices.IndexFunc(worktrees, func(found Worktree) bool { return found.Path == path })
	if index < 0 {
		t.Fatalf("no worktree at %s in %+v", path, worktrees)
	}
	return worktrees[index]
}

func pathsOf(worktrees []Worktree) []string {
	paths := make([]string, 0, len(worktrees))
	for index := range worktrees {
		paths = append(paths, worktrees[index].Path)
	}
	return paths
}

func TestWorktreesReportsTheOccupiedAndTheFreeOnes(t *testing.T) {
	shop := newWorkshop(t)
	occupied := shop.addOccupiedWorktree(t, "linked")
	commitEmpty(t, occupied, "second")
	free := shop.addFreeWorktree(t, "old")

	worktrees := shop.worktrees(t)
	got := worktreeIn(t, worktrees, occupied)
	head := gitenvtest.Git(t, occupied, "rev-parse", "HEAD")
	if got.Session != "linked" || got.Repository != shop.repo || got.Branch != sessionBranchOf("linked") || got.Head != head || got.Dirty || got.FreeSince != nil {
		t.Fatalf("occupied = %+v", got)
	}
	if want := (Comparison{Base: "main", Ahead: 1}); got.Comparison == nil || *got.Comparison != want {
		t.Fatalf("occupied comparison = %+v, want %+v", got.Comparison, want)
	}
	got = worktreeIn(t, worktrees, free)
	if got.Session != "" || got.Branch != sessionBranchOf("old") || got.FreeSince == nil || *got.FreeSince <= 0 {
		t.Fatalf("free = %+v", got)
	}
	if want := (Comparison{Base: "main", Merged: true}); got.Comparison == nil || *got.Comparison != want {
		t.Fatalf("free comparison = %+v, want %+v", got.Comparison, want)
	}
}

func TestWorktreesFindsTheFreeOnesOfEveryKnownRepository(t *testing.T) {
	for name, know := range map[string]func(shop *workshop){
		"project":            func(shop *workshop) { shop.projects = []Project{{Name: "work"}} },
		"project repository": func(shop *workshop) { shop.projects = []Project{{Name: "site", Repositories: []string{"work"}}} },
		"session repository": func(shop *workshop) { shop.occupants = []Occupant{{Session: "bare", Repository: "work"}} },
		"project with session": func(shop *workshop) {
			shop.projects = []Project{{Name: "work"}}
			shop.occupants = []Occupant{{Session: "bare", Repository: "work"}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			shop := newWorkshop(t)
			free := shop.addFreeWorktree(t, "old")
			know(shop)
			if got := pathsOf(shop.worktrees(t)); !slices.Equal(got, []string{free}) {
				t.Fatalf("worktrees = %v, want only %s", got, free)
			}
		})
	}
}

func TestWorktreesReportsTheEditedAndTheMissingOnes(t *testing.T) {
	shop := newWorkshop(t)
	edited := shop.addOccupiedWorktree(t, "edited")
	writeFiles(t, edited, "new")
	missing := shop.sessionPath("gone")
	shop.occupy("gone", missing)

	worktrees := shop.worktrees(t)
	if got := worktreeIn(t, worktrees, edited); !got.Dirty {
		t.Fatalf("a worktree with a new file is not dirty: %+v", got)
	}
	want := Worktree{Path: missing, Repository: shop.repo, Session: "gone", Condition: Missing}
	if got := worktreeIn(t, worktrees, missing); got != want {
		t.Fatalf("missing = %+v, want %+v", got, want)
	}
}

func TestWorktreesReportsAFolderGitDoesNotReadOnlyWhenASessionOccupiesIt(t *testing.T) {
	shop := newWorkshop(t)
	broken := shop.addOccupiedWorktree(t, "broken")
	stray := shop.addFreeWorktree(t, "stray")
	healthy := shop.addOccupiedWorktree(t, "healthy")
	for _, path := range []string{broken, stray} {
		if err := os.Remove(filepath.Join(path, ".git")); err != nil {
			t.Fatal(err)
		}
	}

	worktrees := shop.worktrees(t)
	if got := pathsOf(worktrees); !slices.Equal(got, []string{broken, healthy}) {
		t.Fatalf("worktrees = %v, want %s and %s", got, broken, healthy)
	}
	if worktrees[0].Condition != Broken || worktrees[1].Condition != Readable {
		t.Fatalf("worktrees = %+v, want the first broken and the second readable", worktrees)
	}
}

func TestWorktreesReportsAFolderItCannotInspectAsBroken(t *testing.T) {
	shop := newWorkshop(t)
	healthy := shop.addOccupiedWorktree(t, "healthy")
	unreadable := shop.sessionPath("unreadable") + "\x00"
	shop.occupy("unreadable", unreadable)
	var logged bytes.Buffer
	shop.log = slog.New(slog.NewTextHandler(&logged, nil))

	worktrees := shop.worktrees(t)
	if got := worktreeIn(t, worktrees, unreadable); got.Condition != Broken || got.Session != "unreadable" {
		t.Fatalf("unreadable = %+v, want it broken", got)
	}
	if got := worktreeIn(t, worktrees, healthy); got.Condition != Readable {
		t.Fatalf("healthy = %+v", got)
	}
	if !strings.Contains(logged.String(), "cannot be inspected") || !strings.Contains(logged.String(), "unreadable") {
		t.Fatalf("log = %q, want the cause", logged.String())
	}
}

func TestWorktreesReportsAWorktreeGitCannotReadAsBroken(t *testing.T) {
	shop := newWorkshop(t)
	path := shop.addFreeWorktree(t, "headtime")
	shop.projects = []Project{{Name: "work"}}
	putGitInFront(t, func(git string) string {
		return "case \"$*\" in *\" log \"*\"--format=%ct\"*) exit 1 ;; esac\nexec " + git + " \"$@\"\n"
	})

	if got := shop.worktreeAt(t, path); got.Condition != Broken {
		t.Fatalf("worktree = %+v, want it broken when its last commit cannot be read", got)
	}
}

func TestWorktreesReportsAFreeWorktreeWhoseAgeIsUnknownAsBroken(t *testing.T) {
	shop := newWorkshop(t)
	shop.projects = []Project{{Name: "work"}}
	free := shop.addFreeWorktree(t, "old")
	putGitInFront(t, func(git string) string {
		return "case \"$*\" in *\" log \"*\"--format=%ct\"*) exit 1 ;; esac\nexec " + git + " \"$@\"\n"
	})

	if got := shop.worktreeAt(t, free); got.Condition != Broken || got.FreeSince != nil {
		t.Fatalf("free = %+v, want it broken rather than free since an unknown time", got)
	}
}

func TestWorktreesSkipsAProjectRepositoryItCannotScan(t *testing.T) {
	shop := newWorkshop(t)
	healthy := shop.addFreeWorktree(t, "alpha")
	blockSessionsFolder(t, shop.addRepository(t, "broken", "main"))
	shop.projects = []Project{{Name: "broken"}, {Name: "work"}}

	if got := pathsOf(shop.worktrees(t)); !slices.Equal(got, []string{healthy}) {
		t.Fatalf("worktrees = %v, want only %s", got, healthy)
	}
}

func TestWorktreesFailsWhenItCannotScanTheRepositoryOfASession(t *testing.T) {
	shop := newWorkshop(t)
	blockSessionsFolder(t, shop.repo)
	shop.occupants = []Occupant{{Session: "bare", Repository: "work"}}

	if _, err := shop.inventory().Worktrees(t.Context()); !errors.Is(err, errSessionsRead) {
		t.Fatalf("err = %v, want the unreadable sessions folder", err)
	}
}

func blockSessionsFolder(t *testing.T, repo string) {
	t.Helper()
	sessions := filepath.Join(repo, ".herrscher-sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessions, fixtureInstance), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreesReportsAStaleDefaultBranch(t *testing.T) {
	shop := newWorkshop(t)
	path := shop.addOccupiedWorktree(t, "stale")
	loseDefaultBranch(t, shop.repo)

	if got := shop.worktreeAt(t, path); !got.StaleBase || got.Comparison != nil || got.Condition != Readable {
		t.Fatalf("worktree = %+v, want a stale base and no comparison", got)
	}
}

func TestWorktreesResolvesTheDefaultBranchOncePerRepository(t *testing.T) {
	shop := newWorkshop(t)
	shop.addOccupiedWorktree(t, "one")
	shop.addFreeWorktree(t, "two")
	shop.addFreeWorktree(t, "three")
	calls := filepath.Join(t.TempDir(), "calls")
	putGitInFront(t, func(git string) string { return "echo \"$@\" >> " + calls + "\nexec " + git + " \"$@\"\n" })

	if got := shop.worktrees(t); len(got) != 3 {
		t.Fatalf("listed %d worktrees, want 3", len(got))
	}
	logged, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(logged), "refs/remotes/origin/HEAD"); got != 1 {
		t.Fatalf("default branch resolved %d times for one repository, want once", got)
	}
}

func TestWorktreesLooksAtABoundedNumberOfFoldersAtOnce(t *testing.T) {
	shop := newWorkshop(t)
	shop.addOccupiedWorktree(t, "linked")
	for index := range listParallelism + 2 {
		shop.addFreeWorktree(t, fmt.Sprintf("free%02d", index))
	}
	calls := slowGit(t, "no-such-worktree", shortDelay)

	if got := shop.worktrees(t); len(got) != listParallelism+3 {
		t.Fatalf("listed %d worktrees, want %d", len(got), listParallelism+3)
	}
	if peak := peakInFlight(t, calls); peak > listParallelism || peak < 2 {
		t.Fatalf("%d git calls ran at once, want between 2 and %d", peak, listParallelism)
	}
}

func TestWorktreesAreSortedByPathWhateverTheReplyOrder(t *testing.T) {
	shop := newWorkshop(t)
	slow := shop.addFreeWorktree(t, "aaa-slow")
	occupied := shop.addOccupiedWorktree(t, "mmm")
	last := shop.addFreeWorktree(t, "zzz")
	slowGit(t, "aaa-slow", 6*shortDelay)

	if got := pathsOf(shop.worktrees(t)); !slices.Equal(got, []string{slow, occupied, last}) {
		t.Fatalf("worktrees = %v, want them in path order", got)
	}
}

func slowGit(t *testing.T, slowMarker string, slow time.Duration) string {
	t.Helper()
	calls := filepath.Join(t.TempDir(), "inflight")
	putGitInFront(t, func(git string) string {
		return fmt.Sprintf("echo + >> %[1]s\ncase \"$*\" in *%[2]s*) sleep %[3]g ;; *) sleep %[4]g ;; esac\n%[5]s \"$@\"\nstatus=$?\necho - >> %[1]s\nexit $status\n",
			calls, slowMarker, slow.Seconds(), shortDelay.Seconds(), git)
	})
	return calls
}

func peakInFlight(t *testing.T, calls string) int {
	t.Helper()
	logged, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	running, peak := 0, 0
	for _, mark := range strings.Fields(string(logged)) {
		if mark == "+" {
			running++
			peak = max(peak, running)
			continue
		}
		running--
	}
	return peak
}

func TestWorktreesShareOneBudgetForTheirSizes(t *testing.T) {
	shop := newWorkshop(t)
	places := []place{
		{path: shop.addFreeWorktree(t, "one"), repository: shop.repo},
		{path: shop.addFreeWorktree(t, "two"), repository: shop.repo},
	}

	worktrees, err := shop.inventory().describe(t.Context(), places, NewEntryBudget(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(worktrees) != len(places) {
		t.Fatalf("listed %d worktrees, want %d", len(worktrees), len(places))
	}
	for index := range worktrees {
		if worktrees[index].Usage != (Usage{}) {
			t.Fatalf("%s usage = %+v, want nothing measured once the budget is spent", worktrees[index].Path, worktrees[index].Usage)
		}
	}
}

func TestWorktreesCountTheUnpushedCommitsOfTheirBranchAndNoneWithoutOne(t *testing.T) {
	shop := newWorkshop(t)
	branched := shop.addOccupiedWorktree(t, "branched")
	commitEmpty(t, branched, "second")
	detached := shop.addFreeWorktree(t, "detached")
	gitenvtest.Git(t, detached, "checkout", "-q", "--detach")

	worktrees := shop.worktrees(t)
	if got := worktreeIn(t, worktrees, branched); got.Unpushed == nil || *got.Unpushed != 2 {
		t.Fatalf("branched unpushed = %v, want 2 commits no remote branch holds", got.Unpushed)
	}
	if got := worktreeIn(t, worktrees, detached); got.Unpushed != nil {
		t.Fatalf("detached unpushed = %d, want nil without a branch", *got.Unpushed)
	}
}
