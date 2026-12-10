package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type growingSessions struct{ list []state.Session }

func (g *growingSessions) SnapshotSessions() []state.Session {
	return append([]state.Session(nil), g.list...)
}

type growingCreator struct {
	sessions *growingSessions
	wt       *fakeWTC
}

func (g growingCreator) CreateCoordinated(_ context.Context, s contracts.CreateSession, _, _ string) (contracts.Result, error) {
	g.sessions.list = append(g.sessions.list, state.Session{Name: s.Name, Project: s.Project, Parent: s.Parent, Worktree: "/wt/" + s.Name})
	g.wt.branches[g.wt.Branch(s.Name)] = true
	return contracts.DataResult(s.Name), nil
}

type cohortWorld struct {
	coordinator  *coordinator
	sessions     *growingSessions
	leadMessages []string
}

func newCohortWorld(refusedSeed string) *cohortWorld {
	world := &cohortWorld{sessions: &growingSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}}}
	wt := &fakeWTC{clean: true, branches: make(map[string]bool)}
	seed := func(session, task string) bool {
		if session == refusedSeed {
			return false
		}
		if session == "lead" {
			world.leadMessages = append(world.leadMessages, task)
		}
		return true
	}
	world.coordinator = newCoordinator(newHostMessages(), growingCreator{sessions: world.sessions, wt: wt},
		fakeAgents{known: map[string]bool{"scripter": true, "reviewer": true}}, wt, world.sessions, &fakeCloser{err: errCloseRefused}, seed)
	return world
}

func TestCohortIgnoresAnOrphanLeftByADelegation(t *testing.T) {
	world := newCohortWorld("lead-scripter")
	if _, err := world.coordinator.Delegate(cancelledContext(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	}); err == nil {
		t.Fatal("a delegation whose seed timed out must leave an orphan")
	}

	workers, err := world.coordinator.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "reviewer", Tasks: []string{"relis a", "relis b"},
	})
	if err != nil || len(workers) != 2 {
		t.Fatalf("fanout = %v, %v; want two workers", workers, err)
	}
	for _, worker := range workers {
		if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: worker, Summary: "relu"}); err != nil {
			t.Fatalf("report of %s: %v", worker, err)
		}
	}

	if len(world.leadMessages) != 2 {
		t.Fatalf("lead received %d reports, want 2: %v", len(world.leadMessages), world.leadMessages)
	}
	if !strings.Contains(world.leadMessages[0], "(1/2)") {
		t.Fatalf("first report = %q, want the cohort at (1/2)", world.leadMessages[0])
	}
	if last := world.leadMessages[1]; !strings.Contains(last, "(2/2)") || !strings.Contains(last, "cohorte complète") {
		t.Fatalf("last report = %q, want the sealed cohort complete at (2/2)", last)
	}
}

func TestUnsealedReportTotalExcludesAnOrphan(t *testing.T) {
	world := newCohortWorld("lead-scripter")
	if _, err := world.coordinator.Delegate(cancelledContext(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	}); err == nil {
		t.Fatal("a delegation whose seed timed out must leave an orphan")
	}

	worker, err := world.coordinator.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "reviewer", Task: "relis",
	})
	if err != nil {
		t.Fatalf("delegate to reviewer: %v", err)
	}
	if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: worker, Summary: "relu"}); err != nil {
		t.Fatalf("report of %s: %v", worker, err)
	}

	if len(world.leadMessages) != 1 {
		t.Fatalf("lead received %d reports, want 1: %v", len(world.leadMessages), world.leadMessages)
	}
	if msg := world.leadMessages[0]; !strings.Contains(msg, "(1/1)") || !strings.Contains(msg, "tous les workers ont livré") {
		t.Fatalf("report = %q, want the single delivered worker counted as (1/1) and complete", msg)
	}
}
