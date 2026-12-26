package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAReportDeliveredMarksTheSessionTaskDone(t *testing.T) {
	repo := tempRepo(t)
	lead := sessionWorktree(t, repo, "lead")
	worker := sessionWorktree(t, repo, "w1")
	var seeded []string
	c := renamedCoordinator(t, []state.Session{{Name: "lead", Worktree: lead}, {Name: "w2", Worktree: worker, Parent: "lead"}}, &fakeCreator{}, &seeded)
	var marked []string
	c.markDone = func(name string, done bool) error {
		if done {
			marked = append(marked, name)
		}
		return nil
	}

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "done"}); err != nil {
		t.Fatal(err)
	}
	if len(marked) != 1 || marked[0] != "w2" {
		t.Fatalf("task done marks = %q, want [w2] after a delivered report", marked)
	}
}

func TestAReportNotDeliveredLeavesTaskDoneUnset(t *testing.T) {
	repo := tempRepo(t)
	lead := sessionWorktree(t, repo, "lead")
	worker := sessionWorktree(t, repo, "w1")
	var seeded []string
	c := renamedCoordinator(t, []state.Session{{Name: "lead", Worktree: lead}, {Name: "w2", Worktree: worker, Parent: "lead"}}, &fakeCreator{}, &seeded)
	c.seed = func(string, string, backlog.Handoff) bool { return false }
	var marked []string
	c.markDone = func(name string, _ bool) error {
		marked = append(marked, name)
		return nil
	}

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "done"}); err == nil {
		t.Fatal("a report the parent never received was reported as delivered")
	}
	if len(marked) != 0 {
		t.Fatalf("task done marked %q for an undelivered report", marked)
	}
}
