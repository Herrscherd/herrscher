package host

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type fakeCreator struct {
	spec   contracts.CreateSession
	vendor string
	model  string
	err    error
}

func (f *fakeCreator) Create(_ context.Context, s contracts.CreateSession) (contracts.Result, error) {
	f.spec = s
	return contracts.DataResult(s.Name), f.err
}

func (f *fakeCreator) CreateCoordinated(_ context.Context, s contracts.CreateSession, vendor, model string) (contracts.Result, error) {
	f.spec = s
	f.vendor = vendor
	f.model = model
	return contracts.DataResult(s.Name), f.err
}

type fakeAgents struct {
	known    map[string]bool
	profiles map[string]agent.Agent
	roster   []agent.Agent
}

func (f fakeAgents) Get(name string) (agent.Agent, bool) {
	if a, ok := f.profiles[name]; ok {
		return a, true
	}
	return agent.Agent{}, f.known[name]
}

func (f fakeAgents) List() ([]agent.Agent, error) {
	return f.roster, nil
}

type fakeWTC struct {
	clean        bool
	err          error
	branches     map[string]bool
	cleanBy      map[string]bool
	merge        worktree.MergeOutcome
	mergeConf    []string
	mergeErr     error
	mergedBranch string
	merged       bool
	branchErr    error
}

func (f *fakeWTC) IsCleanAt(_ context.Context, path string) (bool, error) {
	if f.cleanBy != nil {
		return f.cleanBy[path], f.err
	}
	return f.clean, f.err
}
func (f *fakeWTC) Branch(name string) string { return "session/" + name }
func (f *fakeWTC) BranchAt(_ context.Context, path string) (string, error) {
	if f.branchErr != nil {
		return "", f.branchErr
	}
	return "session/" + filepath.Base(path), nil
}

func (f *fakeWTC) BranchExistsAt(_ context.Context, _, branch string) (bool, error) {
	return f.branches[branch], nil
}

func (f *fakeWTC) MergeInto(_ context.Context, _, branch string) (worktree.MergeOutcome, []string, error) {
	f.mergedBranch = branch
	f.merged = true
	return f.merge, f.mergeConf, f.mergeErr
}

type fakeSessions struct{ list []state.Session }

func (f fakeSessions) SnapshotSessions() []state.Session { return f.list }

type fakeCloser struct {
	closed []string
	err    error
}

func (f *fakeCloser) Close(_ context.Context, name string, _ bool) (contracts.Result, error) {
	f.closed = append(f.closed, name)
	return contracts.Result{}, f.err
}

func newTestCoordinator(cr *fakeCreator, known []string, clean bool, sessions []state.Session, seeded *[]string) *coordinator {
	return newTestCoordinatorFull(cr, known, clean, sessions, seeded, nil, &fakeCloser{})
}

func newTestCoordinatorFull(cr *fakeCreator, known []string, clean bool, sessions []state.Session, seeded *[]string, branches map[string]bool, closer *fakeCloser) *coordinator {
	km := make(map[string]bool)
	for _, k := range known {
		km[k] = true
	}
	seed := func(sess, task string, _ backlog.Handoff) bool { *seeded = append(*seeded, sess+"|"+task); return true }
	return newCoordinator(clitext.NewMessages(), cr, fakeAgents{known: km}, &fakeWTC{clean: clean, branches: branches}, fakeSessions{list: sessions}, closer, seed)
}

func TestHandoffCreatesBOnABranchAndSeeds(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}}, &seeded)

	name, err := c.Handoff(context.Background(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if cr.spec.Base != "session/alpha" {
		t.Fatalf("B not based on A's branch: %q", cr.spec.Base)
	}
	if cr.spec.Agent != "scripter" || cr.spec.Project != "game" {
		t.Fatalf("bad spec: %+v", cr.spec)
	}
	if len(seeded) != 1 || !strings.HasSuffix(seeded[0], "|finir le module") {
		t.Fatalf("task not seeded: %v", seeded)
	}
	if seeded[0] != name+"|finir le module" {
		t.Fatalf("seed targeted wrong session: %v (name=%s)", seeded, name)
	}
}

func TestHandoffUnknownAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, nil, true,
		[]state.Session{{Name: "alpha", Worktree: "/wt/alpha"}}, &seeded)
	if _, err := c.Handoff(context.Background(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "ghost", Task: "x",
	}); err == nil {
		t.Fatal("expected error for unknown agent")
	}
	if cr.spec.Name != "" {
		t.Fatal("no session should have been created")
	}
}

func TestHandoffDirtySourceRefused(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, false,
		[]state.Session{{Name: "alpha", Worktree: "/wt/alpha"}}, &seeded)
	if _, err := c.Handoff(context.Background(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatal("expected refusal for dirty source worktree")
	}
	if cr.spec.Name != "" {
		t.Fatal("no session should have been created")
	}
}

func TestHandoffUnknownSource(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true, nil, &seeded)
	if _, err := c.Handoff(context.Background(), contracts.HandoffRequest{
		FromSession: "ghost", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatal("expected error for missing source session")
	}
	if cr.spec.Name != "" {
		t.Fatal("no session should have been created")
	}
}

func TestHandoffPicksFreeNameWhenBranchExists(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	branches := map[string]bool{"session/alpha-scripter": true}
	c := newTestCoordinatorFull(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "alpha", Project: "game", Worktree: "/wt/alpha"}}, &seeded, branches, &fakeCloser{})

	name, err := c.Handoff(context.Background(), contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if name != "alpha-scripter-2" {
		t.Fatalf("expected collision-free name alpha-scripter-2, got %q", name)
	}
	if cr.spec.Name != "alpha-scripter-2" {
		t.Fatalf("B not created with collision-free name: %q", cr.spec.Name)
	}
	if len(seeded) != 1 || seeded[0] != "alpha-scripter-2|finir le module" {
		t.Fatalf("seed did not target collision-free name: %v", seeded)
	}
}

func TestHandoffRollsBackOnSeedTimeout(t *testing.T) {
	cr := &fakeCreator{}
	closer := &fakeCloser{}
	km := map[string]bool{"scripter": true}
	seedFunc := func(_, _ string, _ backlog.Handoff) bool { return false }
	c := newCoordinator(clitext.NewMessages(), cr, fakeAgents{known: km}, &fakeWTC{clean: true}, fakeSessions{list: []state.Session{
		{Name: "alpha", Project: "game", Worktree: "/wt/alpha"},
	}}, closer, seedFunc)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	name, err := c.Handoff(ctx, contracts.HandoffRequest{
		FromSession: "alpha", ToAgent: "scripter", Task: "finir le module",
	})
	if err == nil {
		t.Fatal("expected error for seed timeout")
	}
	if name != "" {
		t.Fatalf("expected empty name on rollback, got %q", name)
	}
	if len(closer.closed) != 1 || closer.closed[0] != "alpha-scripter" {
		t.Fatalf("expected rollback close of alpha-scripter, got %v", closer.closed)
	}
}

func TestSeedWithRetryHonoursCtxCancel(t *testing.T) {
	var attempts int
	seedFunc := func(_, _ string, _ backlog.Handoff) bool { attempts++; return false }
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{}, &fakeWTC{}, fakeSessions{}, &fakeCloser{}, seedFunc)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if ok := c.seedWithRetry(ctx, "b", "task", backlog.Handoff{}); ok {
		t.Fatal("expected seedWithRetry to fail with a cancelled ctx")
	}
	if attempts != 1 {
		t.Fatalf("expected exactly 1 seed attempt with pre-cancelled ctx, got %d", attempts)
	}
}

func TestDelegateCreatesWorkerOnLeadBranchWithParent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}, &seeded)

	worker, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	})
	if err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if worker != "lead-scripter" {
		t.Fatalf("nom worker inattendu: %q", worker)
	}
	if cr.spec.Base != "session/lead" {
		t.Fatalf("worker pas branché sur le tip du lead: %q", cr.spec.Base)
	}
	if cr.spec.Parent != "lead" {
		t.Fatalf("parent non posé sur le worker: %q", cr.spec.Parent)
	}
	if cr.spec.Agent != "scripter" {
		t.Fatalf("agent worker inattendu: %q", cr.spec.Agent)
	}
	if len(seeded) != 1 || seeded[0] != "lead-scripter|écris le module" {
		t.Fatalf("tâche non seedée au worker: %v", seeded)
	}
}

func TestDelegateInheritsCedarTargetFromLeadWithoutAgentOverride(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	parentCmd := "cedar --model gum-5.6-terra --effort medium"
	c := newCoordinator(
		clitext.NewMessages(),
		cr,
		fakeAgents{profiles: map[string]agent.Agent{"scripter": {Name: "scripter"}}},
		&fakeWTC{clean: true},
		fakeSessions{list: []state.Session{{
			Name: "orchestrator", Project: "test", Worktree: "/wt/orchestrator",
			Vendor: "cedar", Cmd: parentCmd,
		}}},
		&fakeCloser{},
		func(sess, task string, _ backlog.Handoff) bool {
			seeded = append(seeded, sess+"|"+task)
			return true
		},
	)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "orchestrator", ToAgent: "scripter", Task: "inspect",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.vendor != "cedar" || cr.spec.Cmd != parentCmd {
		t.Fatalf("worker target = vendor %q cmd %q, want inherited cedar target %q", cr.vendor, cr.spec.Cmd, parentCmd)
	}
}

func TestDelegatePreservesExplicitAgentTargetOverride(t *testing.T) {
	cr := &fakeCreator{}
	c := newCoordinator(
		clitext.NewMessages(),
		cr,
		fakeAgents{profiles: map[string]agent.Agent{"scripter": {
			Name: "scripter", Backend: "banyan", Cmd: "banyan --model spruce",
		}}},
		&fakeWTC{clean: true},
		fakeSessions{list: []state.Session{{
			Name: "orchestrator", Worktree: "/wt/orchestrator",
			Vendor: "cedar", Cmd: "cedar --model gum-5.6-terra --effort medium",
		}}},
		&fakeCloser{},
		func(string, string, backlog.Handoff) bool { return true },
	)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "orchestrator", ToAgent: "scripter", Task: "inspect",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.vendor != "" || cr.spec.Cmd != "" {
		t.Fatalf("coordinator overrode explicit agent target: vendor %q cmd %q", cr.vendor, cr.spec.Cmd)
	}
}

func TestDelegateKeepsBanyanDefaultsWhenNoParentTarget(t *testing.T) {
	cr := &fakeCreator{}
	c := newCoordinator(
		clitext.NewMessages(),
		cr,
		fakeAgents{profiles: map[string]agent.Agent{"scripter": {Name: "scripter"}}},
		&fakeWTC{clean: true},
		fakeSessions{list: []state.Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{},
		func(string, string, backlog.Handoff) bool { return true },
	)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "inspect",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.vendor != "" || cr.spec.Cmd != "" {
		t.Fatalf("default Banyan target should stay implicit, got vendor %q cmd %q", cr.vendor, cr.spec.Cmd)
	}
}

func TestDelegateUnknownAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, nil, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "inconnu", Task: "x",
	}); err == nil {
		t.Fatalf("agent inconnu devrait échouer")
	}
	if cr.spec.Name != "" {
		t.Fatalf("aucune session ne devrait être créée")
	}
}

func TestDelegateDirtyLeadRefused(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, false,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatalf("lead sale devrait être refusé")
	}
	if cr.spec.Name != "" {
		t.Fatalf("aucune session ne devrait être créée sur lead sale")
	}
}

func TestDelegateUnknownLead(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true, nil, &seeded)
	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "ghost", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatalf("lead inconnu devrait échouer")
	}
}

func TestReportDeliversBranchRefAndSummaryToParent(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
		}, &seeded)

	parent, err := c.Report(context.Background(), contracts.ReportRequest{
		FromSession: "worker", Summary: "module commité, 12 tests verts",
	})
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	if parent != "lead" {
		t.Fatalf("parent inattendu: %q", parent)
	}
	if len(seeded) != 1 {
		t.Fatalf("livraison attendue une fois, got %v", seeded)
	}
	if !strings.HasPrefix(seeded[0], "lead|") {
		t.Fatalf("message livré à la mauvaise session: %q", seeded[0])
	}
	if !strings.Contains(seeded[0], "session/worker") || !strings.Contains(seeded[0], "12 tests verts") {
		t.Fatalf("message de livraison incomplet: %q", seeded[0])
	}
}

func TestReportWorkerWithoutParentErrors(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "orphan", Worktree: "/wt/orphan"}}, &seeded)
	if _, err := c.Report(context.Background(), contracts.ReportRequest{
		FromSession: "orphan", Summary: "x",
	}); err == nil {
		t.Fatalf("worker sans parent devrait échouer")
	}
	if len(seeded) != 0 {
		t.Fatalf("rien ne devrait être livré: %v", seeded)
	}
}

func TestReportUnknownWorkerErrors(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, nil, &seeded)
	if _, err := c.Report(context.Background(), contracts.ReportRequest{
		FromSession: "ghost", Summary: "x",
	}); err == nil {
		t.Fatalf("worker inconnu devrait échouer")
	}
}

func TestReportParentGoneErrors(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "worker", Worktree: "/wt/worker", Parent: "lead"}}, &seeded)
	if _, err := c.Report(context.Background(), contracts.ReportRequest{
		FromSession: "worker", Summary: "x",
	}); err == nil {
		t.Fatalf("parent disparu devrait échouer")
	}
	if len(seeded) != 0 {
		t.Fatalf("rien ne devrait être livré si le parent a disparu: %v", seeded)
	}
}

func TestReportDirtyWorkerRefused(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, false,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
		}, &seeded)
	if _, err := c.Report(context.Background(), contracts.ReportRequest{
		FromSession: "worker", Summary: "x",
	}); err == nil {
		t.Fatalf("worker non commité devrait être refusé")
	}
	if len(seeded) != 0 {
		t.Fatalf("rien ne devrait être livré depuis un worker sale: %v", seeded)
	}
}

func TestReportCountsSiblingProgress(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	for _, w := range []string{"w1", "w2", "w3"} {
		if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", w, err)
		}
	}
	if len(seeded) != 3 {
		t.Fatalf("3 livraisons attendues: %v", seeded)
	}
	if !strings.Contains(seeded[0], "(1/3)") {
		t.Fatalf("premier compte faux: %q", seeded[0])
	}
	if !strings.Contains(seeded[1], "(2/3)") {
		t.Fatalf("deuxième compte faux: %q", seeded[1])
	}
	if !strings.Contains(seeded[2], "(3/3)") || !strings.Contains(seeded[2], "tous les workers ont livré") {
		t.Fatalf("dernier compte/suffixe faux: %q", seeded[2])
	}
}

func TestReportAllDoneSuffixOnlyOnLast(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	if strings.Contains(seeded[0], "tous les workers ont livré") {
		t.Fatalf("suffixe prématuré au 1er report: %q", seeded[0])
	}
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if !strings.Contains(seeded[1], "tous les workers ont livré") {
		t.Fatalf("suffixe absent au dernier report: %q", seeded[1])
	}
}

func TestReportDoubleReportIdempotent(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)

	for i := range 2 {
		if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
			t.Fatalf("report w1 #%d: %v", i, err)
		}
	}
	if !strings.Contains(seeded[1], "(1/2)") {
		t.Fatalf("double report devrait rester (1/2): %q", seeded[1])
	}
	if strings.Contains(seeded[1], "tous les workers ont livré") {
		t.Fatalf("double report ne doit pas déclencher tous-livrés: %q", seeded[1])
	}
}

func TestCoordinationViewProjectsJoinState(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 3}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	for _, w := range []string{"w1", "w2"} {
		if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", w, err)
		}
	}

	got, ok := c.CoordinationView("lead")
	if !ok {
		t.Fatal("lead should have a coordination view")
	}
	if got.Role != "lead" || got.Lead != "lead" || got.Reported != 2 || got.Expected != 3 || got.Complete {
		t.Fatalf("got %+v, want lead reported=2 expected=3 complete=false", got)
	}

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w3", Summary: "ok"}); err != nil {
		t.Fatalf("report w3: %v", err)
	}
	got, _ = c.CoordinationView("lead")
	if got.Reported != 3 || !got.Complete {
		t.Fatalf("after last report got %+v, want reported=3 complete=true", got)
	}

	wv, ok := c.CoordinationView("w1")
	if !ok || wv.Role != "worker" || wv.Lead != "lead" {
		t.Fatalf("worker view = %+v ok=%v, want worker lead=lead", wv, ok)
	}

	if _, ok := c.CoordinationView("nope"); ok {
		t.Fatal("unknown session should have no view")
	}
}

func TestCoordinationViewConcurrentWithReport(t *testing.T) {
	var seeded []string
	workers := []state.Session{{Name: "lead", Worktree: "/wt/lead"}}
	names := make([]string, 0, 32)
	for i := range 32 {
		n := fmt.Sprintf("w%d", i)
		names = append(names, n)
		workers = append(workers, state.Session{Person: authz.LocalPersonID, Name: n, Worktree: "/wt/" + n, Parent: "lead"})
	}
	c := newTestCoordinator(&fakeCreator{}, nil, true, workers, &seeded)
	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: len(names)}); err != nil {
		t.Fatalf("seal: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for _, w := range names {
			if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
				t.Errorf("report %s: %v", w, err)
				return
			}
		}
	}()
	for range 500 {
		c.CoordinationView("lead")
	}
	<-done

	got, ok := c.CoordinationView("lead")
	if !ok || got.Reported != len(names) || !got.Complete {
		t.Fatalf("final view = %+v ok=%v, want reported=%d complete=true", got, ok, len(names))
	}
}

func TestRoutePicksAndDelegates(t *testing.T) {
	seeded := make(map[string]string)
	c := newCoordinator(
		clitext.NewMessages(),
		&fakeCreator{},
		fakeAgents{roster: []agent.Agent{
			{Name: "netter", Tags: []string{"network"}},
			{Name: "scripter", Tags: []string{"lua"}},
		}},
		&fakeWTC{clean: true, branches: make(map[string]bool)},
		fakeSessions{list: []state.Session{
			{Name: "lead", Worktree: "/wt/lead", Project: "p"},
		}},
		&fakeCloser{},
		func(session, task string, _ backlog.Handoff) bool { seeded[session] = task; return true },
	)
	agentName, session, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Task: "un module network",
	})
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if agentName != "netter" {
		t.Fatalf("chose %q, want netter", agentName)
	}
	if session != "lead-netter" {
		t.Fatalf("session = %q, want lead-netter", session)
	}
	if seeded[session] != "un module network" {
		t.Fatalf("worker not seeded the task: %v", seeded)
	}
}

func TestRouteEmptyTaskRefused(t *testing.T) {
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{}, &fakeWTC{clean: true},
		fakeSessions{list: []state.Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{}, func(string, string, backlog.Handoff) bool { return true })
	if _, _, err := c.Route(context.Background(), contracts.RouteRequest{FromSession: "lead", Task: "  "}); err == nil {
		t.Fatal("Route empty task = nil err, want refusal")
	}
}

func TestRouteLeadNotFound(t *testing.T) {
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{},
		fakeAgents{roster: []agent.Agent{{Name: "netter", Tags: []string{"network"}}}},
		&fakeWTC{clean: true}, fakeSessions{}, &fakeCloser{},
		func(string, string, backlog.Handoff) bool { return true })
	if _, _, err := c.Route(context.Background(), contracts.RouteRequest{FromSession: "ghost", Task: "network"}); err == nil {
		t.Fatal("Route unknown lead = nil err, want refusal")
	}
}

func TestRouteNoMatchRefused(t *testing.T) {
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{},
		fakeAgents{roster: []agent.Agent{{Name: "scripter", Tags: []string{"lua"}}}},
		&fakeWTC{clean: true, branches: make(map[string]bool)},
		fakeSessions{list: []state.Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{}, func(string, string, backlog.Handoff) bool { return true })
	if _, _, err := c.Route(context.Background(), contracts.RouteRequest{FromSession: "lead", Task: "de la doc markdown"}); err == nil {
		t.Fatal("Route no match = nil err, want refusal")
	}
}

func TestRouteDirtyLeadSpawnsNone(t *testing.T) {
	seeded := make(map[string]string)
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{},
		fakeAgents{roster: []agent.Agent{{Name: "netter", Tags: []string{"network"}}}},
		&fakeWTC{clean: false},
		fakeSessions{list: []state.Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{}, func(session, task string, _ backlog.Handoff) bool { seeded[session] = task; return true })
	if _, _, err := c.Route(context.Background(), contracts.RouteRequest{FromSession: "lead", Task: "network"}); err == nil {
		t.Fatal("Route dirty lead = nil err, want refusal")
	}
	if len(seeded) != 0 {
		t.Fatalf("dirty lead seeded a worker: %v", seeded)
	}
}

func leadWorkerSessions() []state.Session {
	return []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w", Parent: "lead", Worktree: "/wt/w"},
	}
}

func TestMergeDeliversWorkerBranchToLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	fakeWTCOf(t, c.wt).merge = worktree.MergeApplied

	lead, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if lead != "lead" {
		t.Fatalf("lead = %q, want lead", lead)
	}
	if got := fakeWTCOf(t, c.wt).mergedBranch; got != "session/w" {
		t.Fatalf("merged branch = %q, want session/w", got)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "lead|") || !strings.Contains(seeded[0], "w") {
		t.Fatalf("seeded = %v, want one message to lead mentioning w", seeded)
	}
}

func TestMergeConflictAbortsAndReports(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	f := fakeWTCOf(t, c.wt)
	f.merge = worktree.MergeConflict
	f.mergeConf = []string{"a.go", "b.go"}

	lead, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"})
	if err != nil {
		t.Fatalf("conflict must not be an error: %v", err)
	}
	if lead != "lead" {
		t.Fatalf("lead = %q, want lead", lead)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "conflit") || !strings.Contains(seeded[0], "a.go") {
		t.Fatalf("seeded = %v, want conflict diagnostic listing files", seeded)
	}
}

func TestMergeUpToDateIsNeutral(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	fakeWTCOf(t, c.wt).merge = worktree.MergeUpToDate

	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "déjà à jour") {
		t.Fatalf("seeded = %v, want an up-to-date message", seeded)
	}
}

func TestMergeRefusesNonChildWorker(t *testing.T) {
	var seeded []string
	sessions := []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w", Parent: "other", Worktree: "/wt/w"},
	}
	c := newTestCoordinator(&fakeCreator{}, nil, true, sessions, &seeded)

	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for non-child worker")
	}
	if fakeWTCOf(t, c.wt).mergedBranch != "" {
		t.Fatal("MergeInto must not be called on a non-child worker")
	}
}

func TestMergeRefusesDirtyWorker(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	fakeWTCOf(t, c.wt).cleanBy = map[string]bool{"/wt/lead": true, "/wt/w": false}

	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for dirty worker")
	}
	if fakeWTCOf(t, c.wt).mergedBranch != "" {
		t.Fatal("MergeInto must not be called when worker is dirty")
	}
}

func TestMergeRefusesDirtyLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	fakeWTCOf(t, c.wt).cleanBy = map[string]bool{"/wt/lead": false, "/wt/w": true}

	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for dirty lead")
	}
	if fakeWTCOf(t, c.wt).mergedBranch != "" {
		t.Fatal("MergeInto must not be called when lead is dirty")
	}
}

func TestMergeUnknownWorker(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "ghost"}); err == nil {
		t.Fatal("expected refusal for unknown worker")
	}
}

func TestMergeUnknownLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "w", Parent: "lead", Worktree: "/wt/w"}}, &seeded)
	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for unknown lead")
	}
}

func TestForgetPurgesLeadCohort(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	if len(c.reported["lead"]) == 0 {
		t.Fatalf("cohorte du lead devrait être peuplée avant purge")
	}
	c.forget("lead")
	if c.reported["lead"] != nil {
		t.Fatalf("forget(lead) devrait jeter la cohorte, got %v", c.reported["lead"])
	}
}

func TestForgetRemovesWorkerKeepsCountConsistent(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	c.forget("w1")
	if c.reported["lead"]["w1"] {
		t.Fatalf("forget(w1) devrait retirer w1 des livrés")
	}
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if !strings.Contains(seeded[1], "(1/2)") {
		t.Fatalf("w1 périmé ne doit pas gonfler done: %q", seeded[1])
	}
	if strings.Contains(seeded[1], "tous les workers ont livré") {
		t.Fatalf("pas de faux tous-livrés après purge: %q", seeded[1])
	}
}

func TestSealRecordsExpected(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)

	lead, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 3})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if lead != "lead" {
		t.Fatalf("seal should return the lead name, got %q", lead)
	}
	if c.expected["lead"] != 3 {
		t.Fatalf("expected[lead] should be 3, got %d", c.expected["lead"])
	}
}

func TestSealRefusesNonPositive(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)

	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 0}); err == nil {
		t.Fatal("seal with Expected=0 should be refused")
	}
	if _, ok := c.expected["lead"]; ok {
		t.Fatal("refused seal must record nothing")
	}
}

func TestSealRefusesBelowCurrentCohort(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 2}); err == nil {
		t.Fatal("seal below current cohort size (3) should be refused")
	}
	if _, ok := c.expected["lead"]; ok {
		t.Fatal("refused seal must record nothing")
	}
}

func TestSealUnknownLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, nil, &seeded)
	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "ghost", Expected: 1}); err == nil {
		t.Fatal("seal on unknown lead should be refused")
	}
}

func TestReportUsesSealedTotal(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
			{Name: "w3", Worktree: "/wt/w3", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 3}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	for _, w := range []string{"w1", "w2", "w3"} {
		if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: w, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", w, err)
		}
	}
	if !strings.Contains(seeded[0], "(1/3)") || !strings.Contains(seeded[1], "(2/3)") {
		t.Fatalf("sealed counts wrong: %v", seeded)
	}
	if !strings.Contains(seeded[2], "(3/3)") || !strings.Contains(seeded[2], "cohorte complète") {
		t.Fatalf("sealed completion wrong: %q", seeded[2])
	}
}

func TestReportSealedCompleteWording(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		}, &seeded)

	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 1}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	if !strings.Contains(seeded[0], "cohorte complète") {
		t.Fatalf("sealed suffix should be 'cohorte complète': %q", seeded[0])
	}
	if strings.Contains(seeded[0], "tous les workers ont livré") {
		t.Fatalf("sealed cohort must not use the best-effort wording: %q", seeded[0])
	}
}

func TestReportUnsealedStaysBestEffort(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		}, &seeded)

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report: %v", err)
	}
	if !strings.Contains(seeded[0], "(1/1)") || !strings.Contains(seeded[0], "tous les workers ont livré") {
		t.Fatalf("unsealed cohort must keep best-effort wording: %q", seeded[0])
	}
	if strings.Contains(seeded[0], "cohorte complète") {
		t.Fatalf("unsealed cohort must not claim 'cohorte complète': %q", seeded[0])
	}
}

func TestForgetPurgesSeal(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Seal(context.Background(), contracts.SealRequest{FromSession: "lead", Expected: 2}); err != nil {
		t.Fatalf("seal: %v", err)
	}
	c.forget("lead")
	if _, ok := c.expected["lead"]; ok {
		t.Fatal("forget(lead) should purge expected[lead]")
	}
}

type nthFailCreator struct {
	failAt int
	n      int
	last   contracts.CreateSession
}

func (c *nthFailCreator) CreateCoordinated(_ context.Context, s contracts.CreateSession, _, _ string) (contracts.Result, error) {
	c.n++
	c.last = s
	if c.n == c.failAt {
		return contracts.Result{}, fmt.Errorf("create boom at call %d", c.n)
	}
	return contracts.DataResult(s.Name), nil
}

func TestFanOutSpawnsCohort(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}, &seeded)

	spawned, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"t1", "t2", "t3"},
	})
	if err != nil {
		t.Fatalf("fanout: %v", err)
	}
	if len(spawned) != 3 {
		t.Fatalf("attendu 3 workers spawnés, got %v", spawned)
	}
	if len(seeded) != 3 {
		t.Fatalf("attendu 3 tâches seedées, got %v", seeded)
	}
	for i, task := range []string{"t1", "t2", "t3"} {
		if !strings.HasSuffix(seeded[i], "|"+task) {
			t.Fatalf("tâche %d mal seedée: %q", i, seeded[i])
		}
	}
}

func TestFanOutSealsToCohortSize(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)

	if _, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"a", "b", "c"},
	}); err != nil {
		t.Fatalf("fanout: %v", err)
	}
	if c.expected["lead"] != 3 {
		t.Fatalf("cohorte devrait être scellée à 3, got %d", c.expected["lead"])
	}
}

func TestFanOutUnknownAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, nil, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "ghost", Tasks: []string{"a"},
	}); err == nil {
		t.Fatal("agent inconnu devrait échouer")
	}
	if cr.spec.Name != "" {
		t.Fatal("aucune session ne devrait être créée")
	}
	if _, ok := c.expected["lead"]; ok {
		t.Fatal("aucun scellage sur agent inconnu")
	}
}

func TestFanOutLeadNotFound(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true, nil, &seeded)
	if _, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "ghost", ToAgent: "scripter", Tasks: []string{"a"},
	}); err == nil {
		t.Fatal("lead inconnu devrait échouer")
	}
}

func TestFanOutNoTasks(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: nil,
	}); err == nil {
		t.Fatal("fanout sans tâche devrait échouer")
	}
}

func TestFanOutDirtyLeadSpawnsNone(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, false,
		[]state.Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	spawned, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"a", "b"},
	})
	if err == nil {
		t.Fatal("lead sale devrait faire échouer le premier spawn")
	}
	if len(spawned) != 0 {
		t.Fatalf("aucun worker sur lead sale, got %v", spawned)
	}
	if _, ok := c.expected["lead"]; ok {
		t.Fatal("aucun scellage quand rien n'est spawné")
	}
}

func TestFanOutPartialSealsToSpawned(t *testing.T) {
	cr := &nthFailCreator{failAt: 2}
	var seeded []string
	km := map[string]bool{"scripter": true}
	seed := func(sess, task string, _ backlog.Handoff) bool { seeded = append(seeded, sess+"|"+task); return true }
	c := newCoordinator(clitext.NewMessages(), cr, fakeAgents{known: km}, &fakeWTC{clean: true},
		fakeSessions{list: []state.Session{{Name: "lead", Worktree: "/wt/lead"}}}, &fakeCloser{}, seed)

	spawned, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"a", "b", "c"},
	})
	if err == nil {
		t.Fatal("un échec de Create mid-lot doit remonter une erreur")
	}
	if len(spawned) != 1 {
		t.Fatalf("un seul worker devrait survivre, got %v", spawned)
	}
	if c.expected["lead"] != 1 {
		t.Fatalf("scellage devrait suivre le réel (1), got %d", c.expected["lead"])
	}
}

func TestFanOutIncludesPreexistingCohort(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w0", Worktree: "/wt/w0", Parent: "lead"},
		}, &seeded)

	if _, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"a", "b"},
	}); err != nil {
		t.Fatalf("fanout: %v", err)
	}
	if c.expected["lead"] != 3 {
		t.Fatalf("cohorte devrait être scellée à 3 (1 préexistant + 2), got %d", c.expected["lead"])
	}
}

func fakeWTCOf(t *testing.T, wt any) *fakeWTC {
	t.Helper()
	f, ok := wt.(*fakeWTC)
	if !ok {
		t.Fatalf("worktree client is %T, want *fakeWTC", wt)
	}
	return f
}

func newRoleCoordinator(cr sessionCreator, target agent.Agent, lead state.Session, seeded *[]string) *coordinator {
	return newCoordinator(
		clitext.NewMessages(),
		cr,
		fakeAgents{profiles: map[string]agent.Agent{target.Name: target}},
		&fakeWTC{clean: true},
		fakeSessions{list: []state.Session{lead}},
		&fakeCloser{},
		func(sess, task string, _ backlog.Handoff) bool {
			*seeded = append(*seeded, sess+"|"+task)
			return true
		},
	)
}

func TestDelegateAsRoleStartsWorkerOnRoleModel(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "cedar", WorkerModels: map[string]string{"research": "gum-mini"}},
		state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan", Cmd: "banyan --model opal"},
		&seeded)

	worker, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis le code",
	})
	if err != nil {
		t.Fatalf("delegate as role: %v", err)
	}
	if worker != "lead-scripter" {
		t.Fatalf("worker = %q, want lead-scripter", worker)
	}
	if cr.model != "gum-mini" {
		t.Fatalf("worker model = %q, want the role model gum-mini", cr.model)
	}
	if cr.vendor != "cedar" {
		t.Fatalf("worker vendor = %q, want the agent backend cedar", cr.vendor)
	}
	if cr.spec.Cmd != "" {
		t.Fatalf("worker inherited the lead command %q, a role must route by model", cr.spec.Cmd)
	}
	if cr.spec.Agent != "scripter" || cr.spec.Parent != "lead" {
		t.Fatalf("worker agent/parent = %q/%q, want scripter/lead", cr.spec.Agent, cr.spec.Parent)
	}
	if len(seeded) != 1 || seeded[0] != "lead-scripter|lis le code" {
		t.Fatalf("task not seeded to the role worker: %v", seeded)
	}
}

func TestDelegateAsRoleWithoutBackendUsesLeadVendor(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", WorkerModels: map[string]string{"summary": "gum-mini"}},
		state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "cedar"},
		&seeded)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/summary", Task: "résume",
	}); err != nil {
		t.Fatalf("delegate as role: %v", err)
	}
	if cr.vendor != "cedar" || cr.model != "gum-mini" {
		t.Fatalf("worker vendor/model = %q/%q, want cedar/gum-mini", cr.vendor, cr.model)
	}
}

func TestDelegateWithoutRoleKeepsCurrentRouting(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	parentCmd := "banyan --model opal"
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", WorkerModels: map[string]string{"research": "gum-mini"}},
		state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan", Cmd: parentCmd},
		&seeded)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.model != "" {
		t.Fatalf("delegate without a role set model %q, want none", cr.model)
	}
	if cr.vendor != "banyan" || cr.spec.Cmd != parentCmd {
		t.Fatalf("delegate without a role = vendor %q cmd %q, want the lead target", cr.vendor, cr.spec.Cmd)
	}
}

func TestDelegateUnknownRoleRefusedBeforeCreating(t *testing.T) {
	for _, target := range []agent.Agent{
		{Name: "scripter", Backend: "cedar"},
		{Name: "scripter", Backend: "cedar", WorkerModels: map[string]string{"summary": "gum-mini"}},
	} {
		cr := &fakeCreator{}
		var seeded []string
		c := newRoleCoordinator(cr, target,
			state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"},
			&seeded)

		_, err := c.Delegate(context.Background(), contracts.DelegateRequest{
			FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
		})
		if err == nil {
			t.Fatalf("role research of %v must be refused", target.WorkerModels)
		}
		if cr.spec.Name != "" || len(seeded) != 0 {
			t.Fatalf("refused role must create nothing: spec %q seeded %v", cr.spec.Name, seeded)
		}
		if !strings.Contains(err.Error(), "role research is not configured for agent scripter") {
			t.Fatalf("English error does not name the role: %v", err)
		}
		if got := errorText(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, "le rôle research n'est pas configuré pour l'agent scripter") {
			t.Fatalf("French error does not name the role: %q", got)
		}
	}
}

func TestDelegateRoleSpawnFailureNamesRoleAndModelInBothLanguages(t *testing.T) {
	cr := &fakeCreator{err: errors.New("créations refusées")}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "cedar", WorkerModels: map[string]string{"research": "gum-mini"}},
		state.Session{Person: authz.LocalPersonID, Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"},
		&seeded)

	_, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("a failed create must fail the delegation")
	}
	if got := errorText(clitext.NewMessages(), i18n.English, err); !strings.Contains(got, "delegate as scripter/research (model gum-mini)") {
		t.Fatalf("English error does not name the role and model: %q", got)
	}
	if got := errorText(clitext.NewMessages(), i18n.French, err); !strings.Contains(got, "délégation en scripter/research (modèle gum-mini)") {
		t.Fatalf("French error does not name the role and model: %q", got)
	}
}

func TestModelErrorsRenderInFrench(t *testing.T) {
	messages := clitext.NewMessages()
	mismatch := &modelcatalog.BackendMismatchError{Model: "gum-mini", Owner: "cedar", Requested: "banyan"}
	if got := errorText(messages, i18n.French, mismatch); !strings.Contains(got, "le modèle « gum-mini » appartient au backend « cedar »") {
		t.Fatalf("French mismatch error = %q", got)
	}
	if got := errorText(messages, i18n.English, mismatch); got != mismatch.Error() {
		t.Fatalf("English mismatch error = %q, want %q", got, mismatch.Error())
	}
	unknown := &modelcatalog.UnknownModelError{Model: "nope", Policy: "gateway-only"}
	if got := errorText(messages, i18n.French, unknown); !strings.Contains(got, "modèle inconnu « nope »") {
		t.Fatalf("French unknown model error = %q", got)
	}
	if got := errorText(messages, i18n.English, unknown); got != unknown.Error() {
		t.Fatalf("English unknown model error = %q, want %q", got, unknown.Error())
	}
}

func TestDelegateRefusesWhenTheLeadBranchCannotBeRead(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}, &seeded)
	fakeWTCOf(t, c.wt).branchErr = errors.New("HEAD detached")

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris le module",
	}); err == nil {
		t.Fatal("expected refusal when the lead branch cannot be read")
	}
	if cr.spec.Name != "" {
		t.Fatalf("worker created on a guessed base: %+v", cr.spec)
	}
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want no task delivered", seeded)
	}
}

func TestReportRefusesWhenTheWorkerBranchCannotBeRead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "worker", Worktree: "/wt/worker", Parent: "lead"},
		}, &seeded)
	fakeWTCOf(t, c.wt).branchErr = errors.New("HEAD detached")

	if _, err := c.Report(context.Background(), contracts.ReportRequest{
		FromSession: "worker", Summary: "module commité",
	}); err == nil {
		t.Fatal("expected refusal when the worker branch cannot be read")
	}
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want no delivery to the parent", seeded)
	}
}

func TestReportDoesNotCountAWorkerWhoseBranchCannotBeRead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]state.Session{
			{Name: "lead", Worktree: "/wt/lead"},
			{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
			{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
		}, &seeded)
	fake := fakeWTCOf(t, c.wt)

	fake.branchErr = errors.New("HEAD detached")
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err == nil {
		t.Fatal("expected refusal when the worker branch cannot be read")
	}
	fake.branchErr = nil
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "(1/2)") || strings.Contains(seeded[0], "tous les workers ont livré") {
		t.Fatalf("w1 refusée ne doit pas compter comme livrée: %v", seeded)
	}
}

func TestReportRollsBackItsCountWhenDeliveryFails(t *testing.T) {
	var seeded []string
	deliver := false
	sessions := []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	seed := func(sess, task string, _ backlog.Handoff) bool {
		if !deliver {
			return false
		}
		seeded = append(seeded, sess+"|"+task)
		return true
	}
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWTC{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Report(cancelled, contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err == nil {
		t.Fatal("expected delivery failure")
	}

	deliver = true
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "(1/2)") {
		t.Fatalf("la livraison échouée de w1 reste comptée: %v", seeded)
	}
}

func TestReportFailedRepeatKeepsEarlierDelivery(t *testing.T) {
	sessions := []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	var delivered []string
	calls := 0
	repeatCtx, cancelRepeat := context.WithCancel(context.Background())
	defer cancelRepeat()
	seed := func(_, task string, _ backlog.Handoff) bool {
		calls++
		if calls == 2 {
			cancelRepeat()
			return false
		}
		delivered = append(delivered, task)
		return true
	}
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWTC{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err != nil {
		t.Fatalf("report w1: %v", err)
	}
	if _, err := c.Report(repeatCtx, contracts.ReportRequest{FromSession: "w1", Summary: "ok"}); err == nil {
		t.Fatal("expected the repeated delivery of w1 to fail")
	}
	if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w2", Summary: "ok"}); err != nil {
		t.Fatalf("report w2: %v", err)
	}
	last := delivered[len(delivered)-1]
	if !strings.Contains(last, "(2/2)") || !strings.Contains(last, "tous les workers ont livré") {
		t.Fatalf("la livraison réussie de w1 doit rester comptée: %v", delivered)
	}
}

const concurrentReportWindow = 300 * time.Millisecond

func reportWhileFirstDeliveryBlocked(t *testing.T, first, second, then string) []string {
	t.Helper()
	sessions := []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()
	firstSeen := make(chan struct{})
	secondSeen := make(chan struct{})
	var mu sync.Mutex
	var delivered []string
	calls := 0
	seed := func(_, task string, _ backlog.Handoff) bool {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		switch n {
		case 1:
			close(firstSeen)
			select {
			case <-secondSeen:
			case <-time.After(concurrentReportWindow):
			}
			cancelFirst()
			return false
		case 2:
			close(secondSeen)
		}
		mu.Lock()
		delivered = append(delivered, task)
		mu.Unlock()
		return true
	}
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWTC{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := c.Report(firstCtx, contracts.ReportRequest{FromSession: first, Summary: "ok"}); err == nil {
			t.Error("expected the first delivery to fail")
		}
	}()
	<-firstSeen
	go func() {
		defer wg.Done()
		if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: second, Summary: "ok"}); err != nil {
			t.Errorf("report %s: %v", second, err)
		}
	}()
	wg.Wait()

	if then != "" {
		if _, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: then, Summary: "ok"}); err != nil {
			t.Fatalf("report %s: %v", then, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return delivered
}

func TestReportSecondDeliveryOfWorkerSurvivesFailedFirst(t *testing.T) {
	delivered := reportWhileFirstDeliveryBlocked(t, "w1", "w1", "w2")
	last := delivered[len(delivered)-1]
	if !strings.Contains(last, "(2/2)") || !strings.Contains(last, "tous les workers ont livré") {
		t.Fatalf("la seconde livraison de w1 doit compter après l'échec de la première: %v", delivered)
	}
}

func TestReportFailedDeliveryNeverLeaksACompletedCohort(t *testing.T) {
	delivered := reportWhileFirstDeliveryBlocked(t, "w1", "w2", "")
	for _, msg := range delivered {
		if strings.Contains(msg, "tous les workers ont livré") {
			t.Fatalf("« tous » annoncé alors que la livraison de w1 a échoué: %v", delivered)
		}
	}
}

func TestReportCancelledWhileTheDeliveryGateIsHeldLeavesNoMark(t *testing.T) {
	sessions := []state.Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w1", Worktree: "/wt/w1", Parent: "lead"},
		{Name: "w2", Worktree: "/wt/w2", Parent: "lead"},
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	releaseSeed := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseSeed()
	seed := func(_, _ string, _ backlog.Handoff) bool {
		enteredOnce.Do(func() { close(entered) })
		<-release
		return true
	}
	c := newCoordinator(clitext.NewMessages(), &fakeCreator{}, fakeAgents{known: make(map[string]bool)},
		&fakeWTC{clean: true}, fakeSessions{list: sessions}, &fakeCloser{}, seed)

	firstDone := make(chan error, 1)
	go func() {
		_, err := c.Report(context.Background(), contracts.ReportRequest{FromSession: "w1", Summary: "ok"})
		firstDone <- err
	}()
	<-entered

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	secondDone := make(chan error, 1)
	go func() {
		_, err := c.Report(cancelled, contracts.ReportRequest{FromSession: "w2", Summary: "ok"})
		secondDone <- err
	}()

	select {
	case err := <-secondDone:
		var timeout *deliveryTimeoutError
		if !errors.As(err, &timeout) {
			t.Fatalf("err = %v, want deliveryTimeoutError: an annulled report must not wait for the gate", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled report waited for the gate instead of giving up")
	}

	c.mu.Lock()
	marked := c.reported["lead"]["w2"]
	c.mu.Unlock()
	if marked {
		t.Fatal("w2 is marked as delivered although its report was cancelled")
	}
	releaseSeed()
	if err := <-firstDone; err != nil {
		t.Fatalf("first report: %v", err)
	}
}

func TestMergeRefusesWhenTheWorkerBranchCannotBeRead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	fake := fakeWTCOf(t, c.wt)
	fake.branchErr = errors.New("HEAD detached")

	if _, err := c.Merge(context.Background(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal when the worker branch cannot be read")
	}
	if fake.merged {
		t.Fatal("MergeInto must not run without the worker branch")
	}
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want no message to the lead", seeded)
	}
}
