package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/coordinationview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func renamedWorld(lifecycle *fakeLifecycle, sessions ...state.Session) *coordinationWorld {
	world := newCoordinationWorld(lifecycle, sessions...)
	world.worktrees = coordinationview.Worktrees{Worktreer: worktree.NewWorktreer(clitext.NewMessages(), "inst")}
	return world
}

func sessionWorktree(t *testing.T, repo, name string) string {
	t.Helper()
	path, err := worktree.NewWorktreer(clitext.NewMessages(), "inst").Create(t.Context(), repo, name, "")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func commitIn(t *testing.T, dir, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"add", file}, {"commit", "-q", "-m", file}} {
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, argv...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
}

func TestASpawnFromARenamedLeadStartsFromItsRealBranch(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	lead := sessionWorktree(t, repo, "alpha")
	lifecycle := &fakeLifecycle{}
	c := renamedWorld(lifecycle, state.Session{Name: "beta", Worktree: lead}).coordinator()

	if _, err := c.Handoff(t.Context(), contracts.HandoffRequest{FromSession: "beta", ToAgent: "scripter", Task: "go"}); err != nil {
		t.Fatal(err)
	}
	if lifecycle.spec.Base != "session/inst/alpha" {
		t.Fatalf("base = %q, want the branch the lead has checked out, session/inst/alpha", lifecycle.spec.Base)
	}
}

func TestMergingARenamedWorkerMergesItsRealBranch(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	lead := sessionWorktree(t, repo, "lead")
	worker := sessionWorktree(t, repo, "w1")
	commitIn(t, worker, "feature.txt")
	world := renamedWorld(&fakeLifecycle{}, state.Session{Name: "lead", Worktree: lead}, state.Session{Name: "w2", Worktree: worker, Parent: "lead"})

	if _, err := world.coordinator().Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lead, "feature.txt")); err != nil {
		t.Fatalf("the lead did not get the work of the renamed worker: %v (told %q)", err, world.journal.events)
	}
}

func TestAReportFromARenamedWorkerNamesItsRealBranch(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	lead := sessionWorktree(t, repo, "lead")
	worker := sessionWorktree(t, repo, "w1")
	world := renamedWorld(&fakeLifecycle{}, state.Session{Name: "lead", Worktree: lead}, state.Session{Name: "w2", Worktree: worker, Parent: "lead"})

	if _, err := world.coordinator().Report(t.Context(), contracts.ReportRequest{FromSession: "w2", Summary: "done"}); err != nil {
		t.Fatal(err)
	}
	if told := world.journal.events; len(told) != 2 || !strings.Contains(told[0], "session/inst/w1") || told[1] != "done:w2:true" {
		t.Fatalf("report %q, want it to name session/inst/w1, then the worker marked done", told)
	}
}
