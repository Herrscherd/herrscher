package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const worktreeListInstance = "ab12"

type listedWorktree struct {
	Path      string  `json:"path"`
	Repo      string  `json:"repo"`
	Session   *string `json:"session"`
	Missing   bool    `json:"missing"`
	Broken    bool    `json:"broken"`
	Branch    string  `json:"branch"`
	Base      string  `json:"base"`
	Head      string  `json:"head"`
	Dirty     bool    `json:"dirty"`
	Merged    *bool   `json:"merged"`
	BaseStale bool    `json:"baseStale"`
	FreeSince *int64  `json:"freeSince"`
}

func worktreeListFixture(t *testing.T) (string, *state.State) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "work")
	gitIn(t.Context(), t, t.TempDir(), "init", "-q", "-b", "main", repo)
	commitFrame(t, repo, "v1\n")
	return repo, prState(t, repo, "")
}

func managedWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, name)
	gitIn(t.Context(), t, repo, "worktree", "add", "-q", "-b", "session/"+worktreeListInstance+"/"+name, path, "main")
	return path
}

func worktreeRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	return worktreeRegistryLogging(t, st, discardLogger())
}

func worktreeRegistryLogging(t *testing.T, st *state.State, log *slog.Logger) *cli.Registry {
	t.Helper()
	node, err := worktreeFamilyNode(clitext.NewMessages(), fixedLanguage(i18n.English), st, worktree.NewWorktreer(clitext.NewMessages(), worktreeListInstance), worktreeListInstance, log)
	if err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(clitext.NewMessages())
	if err := mountNative(reg, node); err != nil {
		t.Fatal(err)
	}
	return reg
}

func listWorktreesOutput(t *testing.T, reg *cli.Registry) []listedWorktree {
	t.Helper()
	res, err := reg.Dispatch(t.Context(), []string{nsWorktree, verbWorktreeList})
	if err != nil {
		t.Fatal(err)
	}
	out, err := renderResult(res, true)
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Worktrees []listedWorktree `json:"worktrees"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view.Worktrees
}

func worktreeAt(t *testing.T, list []listedWorktree, path string) listedWorktree {
	t.Helper()
	for index := range list {
		if list[index].Path == path {
			return list[index]
		}
	}
	t.Fatalf("no worktree at %s in %+v", path, list)
	return listedWorktree{}
}

func allSessionsJSON(t *testing.T, st *state.State) string {
	t.Helper()
	b, err := json.Marshal(st.SnapshotSessions())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWorktreeListReportsLinkedAndOrphanWorktrees(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	commitFrame(t, linked, "v2\n")
	orphan := managedWorktree(t, repo, "old")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	got := worktreeAt(t, list, linked)
	if got.Session == nil || *got.Session != "linked" || got.Branch != "session/ab12/linked" || got.Base != "main" {
		t.Fatalf("linked = %+v", got)
	}
	if got.Merged == nil || *got.Merged || got.Dirty || len(got.Head) != 40 {
		t.Fatalf("linked state = %+v", got)
	}
	old := worktreeAt(t, list, orphan)
	if old.Session != nil || old.Merged == nil || !*old.Merged || old.Branch != "session/ab12/old" {
		t.Fatalf("orphan = %+v", old)
	}
}

func TestWorktreeListReportsFreeSinceOnlyForWorktreesWithoutASession(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	orphan := managedWorktree(t, repo, "old")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	if got := worktreeAt(t, list, linked); got.FreeSince != nil {
		t.Fatalf("session worktree listed freeSince %d, want none", *got.FreeSince)
	}
	if got := worktreeAt(t, list, orphan); got.FreeSince == nil || *got.FreeSince <= 0 {
		t.Fatalf("orphan worktree freeSince = %v, want the head time", got.FreeSince)
	}
}

func TestWorktreeListReportsDirtyAndMissingWorktrees(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	writeFrame(t, linked, "edited\n")
	missing := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, "gone")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "gone", ChannelID: "chan-gone", Worktree: missing}, nil); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	if got := worktreeAt(t, list, linked); !got.Dirty {
		t.Fatalf("linked with an edited file not dirty: %+v", got)
	}
	gone := worktreeAt(t, list, missing)
	if !gone.Missing || gone.Branch != "" || gone.Merged != nil {
		t.Fatalf("missing = %+v", gone)
	}
}

func TestWorktreeListLeavesStateUntouched(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	before := allSessionsJSON(t, st)

	listWorktreesOutput(t, worktreeRegistry(t, st))

	if after := allSessionsJSON(t, st); after != before {
		t.Fatalf("sessions changed:\nbefore %s\nafter  %s", before, after)
	}
}

func TestWorktreeListSkipsStrayDirectoriesThatAreNotTheirOwnWorktree(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	orphan := managedWorktree(t, repo, "old")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, "stray")
	if err := os.MkdirAll(stray, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stray, "note.txt"), []byte("not a worktree\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	worktreeAt(t, list, orphan)
	for _, entry := range list {
		if entry.Path == stray {
			t.Fatalf("stray directory listed: %+v", entry)
		}
	}
}

func TestWorktreeListMarksLinkedWorktreeWhoseGitStateIsBrokenWithoutFailing(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	healthy := managedWorktree(t, repo, "healthy")
	if err := os.Remove(filepath.Join(linked, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "healthy", ChannelID: "chan-healthy", Worktree: healthy}, nil); err != nil {
		t.Fatal(err)
	}

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	broken := worktreeAt(t, list, linked)
	if !broken.Broken || broken.Branch != "" || broken.Merged != nil {
		t.Fatalf("broken linked = %+v", broken)
	}
	if got := worktreeAt(t, list, healthy); got.Broken || got.Branch != "session/ab12/healthy" {
		t.Fatalf("healthy = %+v", got)
	}
}

func TestWorktreeListMarksAWorktreeThatCannotBeInspectedWithoutFailing(t *testing.T) {
	repo, st := worktreeListFixture(t)
	healthy := managedWorktree(t, repo, "healthy")
	unreadable := filepath.Join(repo, ".herrscher-sessions", worktreeListInstance, "unreadable") + "\x00"
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "healthy", ChannelID: "chan-healthy", Worktree: healthy}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "unreadable", ChannelID: "chan-unreadable", Worktree: unreadable}, nil); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer

	list := listWorktreesOutput(t, worktreeRegistryLogging(t, st, slog.New(slog.NewTextHandler(&logged, nil))))
	if got := worktreeAt(t, list, unreadable); !got.Broken || got.Missing || got.Session == nil || *got.Session != "unreadable" || got.Branch != "" {
		t.Fatalf("unreadable = %+v", got)
	}
	if got := worktreeAt(t, list, healthy); got.Broken || got.Branch != "session/ab12/healthy" {
		t.Fatalf("healthy = %+v", got)
	}
	if !strings.Contains(logged.String(), "cannot be inspected") || !strings.Contains(logged.String(), "unreadable") {
		t.Fatalf("log = %q, want the cause of the unreadable worktree", logged.String())
	}
}

func TestWorktreeListResolvesTheBaseOncePerRepository(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "one")
	managedWorktree(t, repo, "two")
	managedWorktree(t, repo, "three")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "one", ChannelID: "chan-one", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	calls := recordGitCalls(t)

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	if len(list) != 3 {
		t.Fatalf("listed %d worktrees, want 3", len(list))
	}
	logged, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(logged), "refs/remotes/origin/HEAD"); n != 1 {
		t.Fatalf("base resolved %d times for one repository, want 1", n)
	}
}

func recordGitCalls(t *testing.T) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	calls := filepath.Join(t.TempDir(), "calls")
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"$@\" >> " + calls + "\nexec " + realGit + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func TestWorktreeListQueriesAtMostEightWorktreesAtOnce(t *testing.T) {
	repo, st := worktreeListFixture(t)
	linked := managedWorktree(t, repo, "linked")
	for i := range 10 {
		managedWorktree(t, repo, fmt.Sprintf("orphan%02d", i))
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "linked", ChannelID: "chan-linked", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	inFlight := timedGit(t, "no-such-worktree", 50*time.Millisecond)

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	if len(list) != 11 {
		t.Fatalf("listed %d worktrees, want 11", len(list))
	}
	peak := peakInFlight(t, inFlight)
	if peak > 8 || peak < 2 {
		t.Fatalf("at most %d git calls ran at once, want between 2 and 8", peak)
	}
}

func TestWorktreeListReportsEntriesInPathOrderWhateverTheReplyOrder(t *testing.T) {
	repo, st := worktreeListFixture(t)
	slow := managedWorktree(t, repo, "aaa-slow")
	linked := managedWorktree(t, repo, "mmm")
	last := managedWorktree(t, repo, "zzz")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "mmm", ChannelID: "chan-mmm", Worktree: linked}, nil); err != nil {
		t.Fatal(err)
	}
	timedGit(t, "aaa-slow", 300*time.Millisecond)

	list := listWorktreesOutput(t, worktreeRegistry(t, st))
	want := []string{slow, linked, last}
	if len(list) != len(want) {
		t.Fatalf("listed %d worktrees, want %d", len(list), len(want))
	}
	for idx, path := range want {
		if list[idx].Path != path {
			t.Fatalf("entry %d is %s, want %s (path order)", idx, list[idx].Path, path)
		}
	}
}

func timedGit(t *testing.T, slowMarker string, slow time.Duration) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	inFlight := filepath.Join(t.TempDir(), "inflight")
	bin := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\necho + >> %[1]s\ncase \"$*\" in *%[2]s*) sleep %[3]g ;; *) sleep %[4]g ;; esac\n%[5]s \"$@\"\nstatus=$?\necho - >> %[1]s\nexit $status\n",
		inFlight, slowMarker, slow.Seconds(), (50 * time.Millisecond).Seconds(), realGit)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return inFlight
}

func peakInFlight(t *testing.T, log string) int {
	t.Helper()
	logged, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	running, peak := 0, 0
	for _, mark := range strings.Fields(string(logged)) {
		if mark == "+" {
			running++
			peak = max(peak, running)
		} else {
			running--
		}
	}
	return peak
}

func TestWorktreeListReportsAStaleOriginHeadAsBaseStale(t *testing.T) {
	repo, st := worktreeListFixture(t)
	path := managedWorktree(t, repo, "stale")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "stale", ChannelID: "chan-stale", Worktree: path}, nil); err != nil {
		t.Fatal(err)
	}
	gitIn(t.Context(), t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")

	got := worktreeAt(t, listWorktreesOutput(t, worktreeRegistry(t, st)), path)
	if !got.BaseStale || got.Merged != nil || got.Base != "" {
		t.Fatalf("stale origin/HEAD listed as %+v, want baseStale with no merged or base", got)
	}
}

func TestDescribeWorktreesMarksEveryWorktreeIncompleteOnceTheSharedBudgetIsSpent(t *testing.T) {
	repo, _ := worktreeListFixture(t)
	candidates := []worktreeCandidate{
		{path: managedWorktree(t, repo, "one"), repo: repo},
		{path: managedWorktree(t, repo, "two"), repo: repo},
	}
	worktrees := worktree.NewWorktreer(clitext.NewMessages(), worktreeListInstance)
	entries, err := describeWorktrees(t.Context(), worktrees, candidates, worktree.NewEntryBudget(0), discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(candidates) {
		t.Fatalf("listed %d worktrees, want %d", len(entries), len(candidates))
	}
	for _, entry := range entries {
		if entry.SizeComplete == nil || *entry.SizeComplete || entry.Size == nil || *entry.Size != 0 {
			t.Fatalf("%s = size %v complete %v, want size 0 and sizeComplete false", entry.Path, entry.Size, entry.SizeComplete)
		}
	}
}

func failGitLogHeadTime(t *testing.T) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in *\" log \"*\"--format=%ct\"*) exit 1 ;; esac\nexec " + realGit + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestFillWorktreeReportsAFailedHeadTimeInsteadOfListingTheWorktree(t *testing.T) {
	repo, _ := worktreeListFixture(t)
	path := managedWorktree(t, repo, "headtime")
	failGitLogHeadTime(t)

	_, err := fillWorktree(t.Context(), worktree.NewWorktreer(clitext.NewMessages(), worktreeListInstance), newBaseResolver(), worktree.NewEntryBudget(worktree.TotalUsageEntries), worktreeCandidate{path: path, repo: repo})
	if err == nil {
		t.Fatal("fillWorktree of a worktree whose head time cannot be read returned no error")
	}
}
