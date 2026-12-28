package coordination

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestForgetPurgesLeadCohort(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	if len(c.Cohorts.reported["lead"]) == 0 {
		t.Fatalf("cohorte du lead devrait être peuplée avant purge")
	}
	c.Cohorts.Forget("lead")
	if c.Cohorts.reported["lead"] != nil {
		t.Fatalf("forget(lead) devrait jeter la cohorte, got %v", c.Cohorts.reported["lead"])
	}
}

func TestForgetRemovesWorkerKeepsCountConsistent(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	c.Cohorts.Forget("w1")
	if c.Cohorts.reported["lead"]["w1"] {
		t.Fatalf("forget(w1) devrait retirer w1 des livrés")
	}
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if !strings.Contains(seeded[1], "(1/2)") {
		t.Fatalf("w1 périmé ne doit pas gonfler done: %q", seeded[1])
	}
	if strings.Contains(seeded[1], "every worker has delivered") {
		t.Fatalf("pas de faux tous-livrés après purge: %q", seeded[1])
	}
}

func TestSealRecordsExpected(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)

	lead, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 3})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if lead != "lead" {
		t.Fatalf("seal should return the lead name, got %q", lead)
	}
	if c.Cohorts.expected["lead"] != 3 {
		t.Fatalf("expected[lead] should be 3, got %d", c.Cohorts.expected["lead"])
	}
}

func TestSealRefusesNonPositive(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)

	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 0}); err == nil {
		t.Fatal("seal with Expected=0 should be refused")
	}
	if _, ok := c.Cohorts.expected["lead"]; ok {
		t.Fatal("refused seal must record nothing")
	}
}

func TestSealRefusesBelowCurrentCohort(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 2}); err == nil {
		t.Fatal("seal below current cohort size (3) should be refused")
	}
	if _, ok := c.Cohorts.expected["lead"]; ok {
		t.Fatal("refused seal must record nothing")
	}
}

func TestSealUnknownLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, nil, &seeded)
	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "ghost", Expected: 1}); err == nil {
		t.Fatal("seal on unknown lead should be refused")
	}
}

func TestReportUsesSealedTotal(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 3}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	for _, w := range []string{"w1", "w2", "w3"} {
		if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", w, err)
		}
	}
	if !strings.Contains(seeded[0], "(1/3)") || !strings.Contains(seeded[1], "(2/3)") {
		t.Fatalf("sealed counts wrong: %v", seeded)
	}
	if !strings.Contains(seeded[2], "(3/3)") || !strings.Contains(seeded[2], "cohort complete") {
		t.Fatalf("sealed completion wrong: %q", seeded[2])
	}
}

func TestReportSealedCompleteWording(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 1}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	if !strings.Contains(seeded[0], "cohort complete") {
		t.Fatalf("sealed suffix should be 'cohort complete': %q", seeded[0])
	}
	if strings.Contains(seeded[0], "every worker has delivered") {
		t.Fatalf("sealed cohort must not use the best-effort wording: %q", seeded[0])
	}
}

func TestForgetPurgesSeal(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 2}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	c.Cohorts.Forget("lead")
	if _, ok := c.Cohorts.expected["lead"]; ok {
		t.Fatal("forget(lead) should purge expected[lead]")
	}
}
