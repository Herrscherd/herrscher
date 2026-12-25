package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type growingSessions struct{ list []state.Session }

func (g *growingSessions) SnapshotSessions() []state.Session {
	return append([]state.Session(nil), g.list...)
}

func (g *growingSessions) remove(name string) {
	kept := g.list[:0]
	for idx := range g.list {
		if g.list[idx].Name != name {
			kept = append(kept, g.list[idx])
		}
	}
	g.list = kept
}

type growingCreator struct {
	sessions *growingSessions
	wt       *fakeWTC
}

func (g growingCreator) CreateCoordinated(_ context.Context, s contracts.CreateSession, _, _ string) (contracts.Result, error) {
	g.sessions.list = append(g.sessions.list, state.Session{Person: authz.LocalPersonID, Name: s.Name, Project: s.Project, Parent: s.Parent, Worktree: "/wt/" + s.Name})
	g.wt.branches[g.wt.Branch(s.Name)] = true
	return contracts.DataResult(s.Name), nil
}

type cohortWorld struct {
	coordinator  *coordinator
	sessions     *growingSessions
	wt           *fakeWTC
	refusedSeed  string
	leadMessages []string
}

func newCohortWorld() *cohortWorld {
	world := &cohortWorld{
		sessions:    &growingSessions{list: []state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}},
		wt:          &fakeWTC{clean: true, branches: make(map[string]bool)},
		refusedSeed: "lead-scripter",
	}
	seed := func(session, task string, _ backlog.Handoff) bool {
		if session == world.refusedSeed {
			return false
		}
		if session == "lead" {
			world.leadMessages = append(world.leadMessages, task)
		}
		return true
	}
	world.coordinator = newCoordinator(clitext.NewMessages(), growingCreator{sessions: world.sessions, wt: world.wt},
		fakeAgents{known: map[string]bool{"scripter": true, "reviewer": true}}, world.wt, world.sessions, &fakeCloser{err: errCloseRefused}, seed)
	return world
}

func (w *cohortWorld) leaveOrphan(t *testing.T) {
	t.Helper()
	if _, err := w.coordinator.Delegate(cancelledContext(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	}); err == nil {
		t.Fatal("a delegation whose seed timed out must leave an orphan")
	}
}

func TestCohortIgnoresAnOrphanLeftByADelegation(t *testing.T) {
	world := newCohortWorld()
	world.leaveOrphan(t)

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

func TestOrphanCannotReportIntoASealedCohort(t *testing.T) {
	world := newCohortWorld()
	world.leaveOrphan(t)

	workers, err := world.coordinator.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "reviewer", Tasks: []string{"relis"},
	})
	if err != nil || len(workers) != 1 {
		t.Fatalf("fanout = %v, %v; want one worker", workers, err)
	}
	if _, err := world.coordinator.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 1}); err != nil {
		t.Fatalf("seal: %v", err)
	}

	if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: "lead-scripter", Summary: "fini"}); err == nil {
		t.Fatal("an orphan must not report into the cohort")
	} else if _, found := errors.AsType[*orphanReportError](err); !found {
		t.Fatalf("orphan report error = %v, want the typed orphan refusal", err)
	}
	if len(world.leadMessages) != 0 {
		t.Fatalf("the lead received the orphan report: %v", world.leadMessages)
	}

	if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: workers[0], Summary: "relu"}); err != nil {
		t.Fatalf("report of %s: %v", workers[0], err)
	}
	if len(world.leadMessages) != 1 {
		t.Fatalf("lead received %d reports, want 1: %v", len(world.leadMessages), world.leadMessages)
	}
	if msg := world.leadMessages[0]; !strings.Contains(msg, "(1/1)") || !strings.Contains(msg, "cohorte complète") {
		t.Fatalf("report = %q, want the real worker alone at (1/1), complete", msg)
	}
}

func TestUnsealedReportTotalExcludesAnOrphan(t *testing.T) {
	world := newCohortWorld()
	world.leaveOrphan(t)

	worker, err := world.coordinator.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "reviewer", Task: "relis",
	})
	if err != nil {
		t.Fatalf("delegate to reviewer: %v", err)
	}
	if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: worker, Summary: "relu"}); err != nil {
		t.Fatalf("report of %s: %v", worker, err)
	}
	if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: "lead-scripter", Summary: "fini"}); err == nil {
		t.Fatal("an orphan must not report into an unsealed cohort")
	}

	if len(world.leadMessages) != 1 {
		t.Fatalf("lead received %d reports, want 1: %v", len(world.leadMessages), world.leadMessages)
	}
	if msg := world.leadMessages[0]; !strings.Contains(msg, "(1/1)") || !strings.Contains(msg, "tous les workers ont livré") {
		t.Fatalf("report = %q, want the single delivered worker counted as (1/1) and complete", msg)
	}
}

func TestRecreatedWorkerUnderAnOrphanedNameIsCounted(t *testing.T) {
	world := newCohortWorld()
	world.leaveOrphan(t)
	world.sessions.remove("lead-scripter")
	delete(world.wt.branches, world.wt.Branch("lead-scripter"))
	world.refusedSeed = ""

	worker, err := world.coordinator.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	})
	if err != nil {
		t.Fatalf("delegate after the orphan was closed: %v", err)
	}
	if worker != "lead-scripter" {
		t.Fatalf("recreated worker = %q, want the freed name lead-scripter", worker)
	}
	if _, err := world.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: worker, Summary: "écrit"}); err != nil {
		t.Fatalf("report of the recreated worker: %v", err)
	}
	if len(world.leadMessages) != 1 {
		t.Fatalf("lead received %d reports, want 1: %v", len(world.leadMessages), world.leadMessages)
	}
	if msg := world.leadMessages[0]; !strings.Contains(msg, "(1/1)") || !strings.Contains(msg, "tous les workers ont livré") {
		t.Fatalf("report = %q, want the recreated worker counted as (1/1) and complete", msg)
	}
}

func TestForgottenOrphanLeavesNoMarkBehind(t *testing.T) {
	world := newCohortWorld()
	world.leaveOrphan(t)
	world.coordinator.forget("lead-scripter")
	world.recreateByHand("lead-scripter", "")

	world.assertSoleWorkerDelivers(t, "lead-scripter")
}

func TestSessionRecreatedUnderAnOrphanedNameIsNotAnOrphan(t *testing.T) {
	world := newCohortWorld()
	world.leaveOrphan(t)
	world.recreateByHand("lead-scripter", "incarnation-neuve")

	world.assertSoleWorkerDelivers(t, "lead-scripter")
}

func (w *cohortWorld) recreateByHand(name, incarnation string) {
	w.sessions.remove(name)
	w.sessions.list = append(w.sessions.list, state.Session{
		Name: name, Incarnation: incarnation, Project: "proj", Parent: "lead", Worktree: "/wt/" + name,
	})
}

func (w *cohortWorld) assertSoleWorkerDelivers(t *testing.T, worker string) {
	t.Helper()
	if _, err := w.coordinator.Report(context.Background(), contracts.ReportRequest{FromSession: worker, Summary: "fait"}); err != nil {
		t.Fatalf("report of %s: %v", worker, err)
	}
	if len(w.leadMessages) != 1 || !strings.Contains(w.leadMessages[0], "(1/1)") {
		t.Fatalf("lead messages = %v, want one report counted as (1/1)", w.leadMessages)
	}
}
