package coordination

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestDelegateCreatesWorkerOnLeadBranchWithParent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}, &seeded)

	worker, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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
		cr,
		fakeAgents{profiles: map[string]Agent{"scripter": {Name: "scripter"}}},
		&fakeWorktrees{clean: true},
		fakeSessions{list: []Session{{
			Name: "orchestrator", Project: "test", Worktree: "/wt/orchestrator",
			Vendor: "cedar", Cmd: parentCmd,
		}}},
		&fakeCloser{},
		func(sess, task string, _ backlog.Handoff) bool {
			seeded = append(seeded, sess+"|"+task)
			return true
		},
	)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "orchestrator", ToAgent: "scripter", Task: "inspect",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.spec.Vendor != "cedar" || cr.spec.Cmd != parentCmd {
		t.Fatalf("worker target = vendor %q cmd %q, want inherited cedar target %q", cr.spec.Vendor, cr.spec.Cmd, parentCmd)
	}
}

func TestDelegatePreservesExplicitAgentTargetOverride(t *testing.T) {
	cr := &fakeCreator{}
	c := newCoordinator(
		cr,
		fakeAgents{profiles: map[string]Agent{"scripter": {
			Name: "scripter", Backend: "banyan", Cmd: "banyan --model spruce",
		}}},
		&fakeWorktrees{clean: true},
		fakeSessions{list: []Session{{
			Name: "orchestrator", Worktree: "/wt/orchestrator",
			Vendor: "cedar", Cmd: "cedar --model gum-5.6-terra --effort medium",
		}}},
		&fakeCloser{},
		func(string, string, backlog.Handoff) bool { return true },
	)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "orchestrator", ToAgent: "scripter", Task: "inspect",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.spec.Vendor != "" || cr.spec.Cmd != "" {
		t.Fatalf("coordinator overrode explicit agent target: vendor %q cmd %q", cr.spec.Vendor, cr.spec.Cmd)
	}
}

func TestDelegateKeepsBanyanDefaultsWhenNoParentTarget(t *testing.T) {
	cr := &fakeCreator{}
	c := newCoordinator(
		cr,
		fakeAgents{profiles: map[string]Agent{"scripter": {Name: "scripter"}}},
		&fakeWorktrees{clean: true},
		fakeSessions{list: []Session{{Name: "lead", Worktree: "/wt/lead"}}},
		&fakeCloser{},
		func(string, string, backlog.Handoff) bool { return true },
	)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "inspect",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.spec.Vendor != "" || cr.spec.Cmd != "" {
		t.Fatalf("default Banyan target should stay implicit, got vendor %q cmd %q", cr.spec.Vendor, cr.spec.Cmd)
	}
}

func TestDelegateUnknownAgent(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, nil, true,
		[]Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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
		[]Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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
	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "ghost", ToAgent: "scripter", Task: "x",
	}); err == nil {
		t.Fatalf("lead inconnu devrait échouer")
	}
}

func TestDelegateRefusesWhenTheLeadBranchCannotBeRead(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newTestCoordinator(cr, []string{"scripter"}, true,
		[]Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}, &seeded)
	worktreesOf(t, c).branchErr = errors.New("HEAD detached")

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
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
