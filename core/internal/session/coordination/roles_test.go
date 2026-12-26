package coordination

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestDelegateAsRoleStartsWorkerOnRoleModel(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan", Cmd: "banyan --model opal"},
		&seeded)

	worker, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis le code",
	})
	if err != nil {
		t.Fatalf("delegate as role: %v", err)
	}
	if worker != "lead-scripter" {
		t.Fatalf("worker = %q, want lead-scripter", worker)
	}
	if cr.spec.Model != "gum-mini" {
		t.Fatalf("worker model = %q, want the role model gum-mini", cr.spec.Model)
	}
	if cr.spec.Vendor != "cedar" {
		t.Fatalf("worker vendor = %q, want the agent backend cedar", cr.spec.Vendor)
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
		Agent{Name: "scripter", Roles: map[string]string{"summary": "gum-mini"}},
		Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "cedar"},
		&seeded)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/summary", Task: "résume",
	}); err != nil {
		t.Fatalf("delegate as role: %v", err)
	}
	if cr.spec.Vendor != "cedar" || cr.spec.Model != "gum-mini" {
		t.Fatalf("worker vendor/model = %q/%q, want cedar/gum-mini", cr.spec.Vendor, cr.spec.Model)
	}
}

func TestDelegateWithoutRoleKeepsCurrentRouting(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	parentCmd := "banyan --model opal"
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Roles: map[string]string{"research": "gum-mini"}},
		Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan", Cmd: parentCmd},
		&seeded)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Task: "écris",
	}); err != nil {
		t.Fatalf("delegate: %v", err)
	}
	if cr.spec.Model != "" {
		t.Fatalf("delegate without a role set model %q, want none", cr.spec.Model)
	}
	if cr.spec.Vendor != "banyan" || cr.spec.Cmd != parentCmd {
		t.Fatalf("delegate without a role = vendor %q cmd %q, want the lead target", cr.spec.Vendor, cr.spec.Cmd)
	}
}

func TestDelegateUnknownRoleRefusedBeforeCreating(t *testing.T) {
	for _, target := range []Agent{
		{Name: "scripter", Backend: "cedar"},
		{Name: "scripter", Backend: "cedar", Roles: map[string]string{"summary": "gum-mini"}},
	} {
		cr := &fakeCreator{}
		var seeded []string
		c := newRoleCoordinator(cr, target,
			Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"},
			&seeded)

		_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
			FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
		})
		if err == nil {
			t.Fatalf("role research of %v must be refused", target.Roles)
		}
		if cr.spec.Name != "" || len(seeded) != 0 {
			t.Fatalf("refused role must create nothing: spec %q seeded %v", cr.spec.Name, seeded)
		}
		if !strings.Contains(err.Error(), "role research is not configured for agent scripter") {
			t.Fatalf("English error does not name the role: %v", err)
		}
		if got := said(i18n.French, err); !strings.Contains(got, "le rôle research n'est pas configuré pour l'agent scripter") {
			t.Fatalf("French error does not name the role: %q", got)
		}
	}
}

func TestDelegateRoleSpawnFailureNamesRoleAndModelInBothLanguages(t *testing.T) {
	cr := &fakeCreator{err: errors.New("créations refusées")}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"},
		&seeded)

	_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("a failed create must fail the delegation")
	}
	if got := said(i18n.English, err); !strings.Contains(got, "delegate as scripter/research (model gum-mini)") {
		t.Fatalf("English error does not name the role and model: %q", got)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "délégation en scripter/research (modèle gum-mini)") {
		t.Fatalf("French error does not name the role and model: %q", got)
	}
}

func TestFanOutAsRoleRunsEveryWorkerOnTheMappedModel(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	workers, err := c.FanOut(t.Context(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/research", Tasks: []string{"lis a", "lis b"},
	})
	if err != nil {
		t.Fatalf("fanout as role: %v", err)
	}
	if len(workers) != 2 || len(cr.workers) != 2 {
		t.Fatalf("fanout must create one worker per task: workers %v specs %d", workers, len(cr.workers))
	}
	for idx := range cr.workers {
		if cr.workers[idx].Agent != "scripter" {
			t.Fatalf("worker %d runs agent %q, want scripter", idx, cr.workers[idx].Agent)
		}
		if cr.workers[idx].Vendor != "cedar" || cr.workers[idx].Model != "gum-mini" {
			t.Fatalf("worker %d vendor/model = %q/%q, want cedar/gum-mini", idx, cr.workers[idx].Vendor, cr.workers[idx].Model)
		}
	}
}

func TestFanOutWithoutRoleLeavesTheModelUnset(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	if _, err := c.FanOut(t.Context(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"lis a"},
	}); err != nil {
		t.Fatalf("plain fanout: %v", err)
	}
	if len(cr.workers) != 1 || cr.workers[0].Model != "" || cr.workers[0].Vendor != "" {
		t.Fatalf("plain fanout must not take a role model: vendor %q model %q", cr.workers[0].Vendor, cr.workers[0].Model)
	}
}

func TestFanOutAsRoleRefusesAnUnknownRoleBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	_, err := c.FanOut(t.Context(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/absent", Tasks: []string{"lis a", "lis b"},
	})
	if err == nil {
		t.Fatal("a fanout on an unmapped role must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused fanout must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
}

func TestFanOutAsRoleRefusesMalformedWorkerModelsBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", RolesErr: errUnreadableRoles},
		leadForRoles(), &seeded)

	_, err := c.FanOut(t.Context(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/research", Tasks: []string{"lis a"},
	})
	if err == nil {
		t.Fatal("malformed worker-models must refuse the fanout")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused fanout must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if !errors.Is(err, errUnreadableRoles) {
		t.Fatalf("the refusal must carry the cause of the unreadable roles: %v", err)
	}
}

func TestDelegateAsRoleRefusesARequestedModelThatIsNotTheMappedOne(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Role: "research", Model: "gum-big", Task: "lis",
	})
	if err == nil {
		t.Fatal("a requested model other than the mapped one must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused model must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if got := said(i18n.English, err); !strings.Contains(got, "model gum-big is not the one mapped to role research of agent scripter, which is gum-mini") {
		t.Fatalf("English error does not name both models: %q", got)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "n'est pas celui mappé au rôle") || !strings.Contains(got, "gum-big") || !strings.Contains(got, "gum-mini") {
		t.Fatalf("French error does not name both models: %q", got)
	}
}

func TestDelegateAsRoleAcceptsTheMappedModelWhenItIsRequested(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	if _, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Role: "research", Model: "gum-mini", Task: "lis",
	}); err != nil {
		t.Fatalf("delegate with the mapped model: %v", err)
	}
	if len(cr.workers) != 1 || cr.workers[0].Model != "gum-mini" {
		t.Fatalf("worker model = %v, want gum-mini", cr.workers[0].Model)
	}
}

func TestRouteAsRolePicksAmongTheAgentsDeclaringTheRole(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []Agent{
		{Name: "alpha", Backend: "cedar", Tags: []string{"report", "summary"}},
		{Name: "beta", Backend: "cedar", Tags: []string{"report"}, Roles: map[string]string{"research": "gum-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	chosen, session, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "report summary",
	})
	if err != nil {
		t.Fatalf("route as role: %v", err)
	}
	if chosen != "beta" || session == "" {
		t.Fatalf("route as role chose %q (session %q), want beta", chosen, session)
	}
	if len(cr.workers) != 1 || cr.workers[0].Model != "gum-mini" || cr.workers[0].Vendor != "cedar" {
		t.Fatalf("routed worker vendor/model = %v/%v, want cedar/gum-mini", cr.workers[0].Vendor, cr.workers[0].Model)
	}
}

func TestPlainRouteStillPicksTheBestTaggedAgentWhateverItsRoles(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []Agent{
		{Name: "alpha", Backend: "cedar", Tags: []string{"report", "summary"}},
		{Name: "beta", Backend: "cedar", Tags: []string{"report"}, Roles: map[string]string{"research": "gum-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	chosen, _, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Task: "report summary",
	})
	if err != nil {
		t.Fatalf("plain route: %v", err)
	}
	if chosen != "alpha" {
		t.Fatalf("plain route chose %q, want alpha", chosen)
	}
	if cr.workers[0].Model != "" {
		t.Fatalf("plain route must not set a role model: %q", cr.workers[0].Model)
	}
}

func TestRouteAsRoleWithoutDeclaringAgentCreatesNothing(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []Agent{
		{Name: "alpha", Backend: "cedar", Tags: []string{"report"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	_, _, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "report",
	})
	if err == nil {
		t.Fatal("a role no agent declares must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused route must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if got := said(i18n.English, err); !strings.Contains(got, "no agent declares role research and matches the task") {
		t.Fatalf("English error = %q", got)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "aucun agent ne déclare le rôle") || !strings.Contains(got, "research") {
		t.Fatalf("French error = %q", got)
	}
}

func TestRouteAsRoleRefusesAMatchingAgentWhoseWorkerModelsCannotBeRead(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []Agent{
		{Name: "broken", Backend: "cedar", Tags: []string{"report"}, RolesErr: errUnreadableRoles},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	_, _, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "report",
	})
	if err == nil {
		t.Fatal("a route to an agent with malformed worker-models must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused route must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if !errors.Is(err, errUnreadableRoles) {
		t.Fatalf("the refusal must carry the cause of the unreadable roles: %v", err)
	}
	if got := said(i18n.English, err); !strings.HasPrefix(got, "route: ") {
		t.Fatalf("English route refusal must be prefixed by route: %q", got)
	}
	if got := said(i18n.French, err); !strings.HasPrefix(got, "routage : ") {
		t.Fatalf("French route refusal must be prefixed by routage : %q", got)
	}
}

func TestFanOutAsRoleRefusesABrokenAgentWithItsOwnPrefix(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", RolesErr: errUnreadableRoles},
		leadForRoles(), &seeded)

	_, err := c.FanOut(t.Context(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/research", Tasks: []string{"lis a"},
	})
	if err == nil {
		t.Fatal("a fanout to an agent with malformed worker-models must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused fanout must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if got := said(i18n.English, err); !strings.HasPrefix(got, "fanout: ") || !errors.Is(err, errUnreadableRoles) {
		t.Fatalf("English fanout refusal must be prefixed by fanout: and carry the cause: %q", got)
	}
	if got := said(i18n.French, err); !strings.HasPrefix(got, "diffusion : ") {
		t.Fatalf("French fanout refusal must be prefixed by diffusion : %q", got)
	}
}

func TestDelegateWithoutABackendNamesTheAgentRoleAndModel(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	lead := Session{Name: "lead", Project: "proj", Worktree: "/wt/lead"}
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Roles: map[string]string{"research": "gum-mini"}},
		lead, &seeded)

	_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis a",
	})
	if err == nil {
		t.Fatal("a delegation to a role without any backend must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused delegation must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if got := said(i18n.English, err); !strings.HasPrefix(got, "delegate: ") || !strings.Contains(got, "as scripter/research (model gum-mini)") {
		t.Fatalf("English refusal must name the agent, role and model: %q", got)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "en scripter/research (modèle gum-mini)") {
		t.Fatalf("French refusal must name the agent, role and model: %q", got)
	}
}

func TestDelegateAndFanOutRefuseAnEmptyAgentNameBeforeCreatingAnything(t *testing.T) {
	for _, toAgent := range []string{"/", "/research"} {
		cr := &roleCreator{}
		var seeded []string
		c := newRoleCoordinator(cr,
			Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
			leadForRoles(), &seeded)

		_, delegateErr := c.Delegate(t.Context(), contracts.DelegateRequest{
			FromSession: "lead", ToAgent: toAgent, Task: "lis a",
		})
		if delegateErr == nil {
			t.Fatalf("%q: a delegation without an agent name must be refused", toAgent)
		}
		_, fanOutErr := c.FanOut(t.Context(), contracts.FanOutRequest{
			FromSession: "lead", ToAgent: toAgent, Tasks: []string{"lis a"},
		})
		if fanOutErr == nil {
			t.Fatalf("%q: a fanout without an agent name must be refused", toAgent)
		}
		if len(cr.workers) != 0 || len(seeded) != 0 {
			t.Fatalf("%q: refused requests must create nothing: specs %d seeded %v", toAgent, len(cr.workers), seeded)
		}
		if got := said(i18n.English, delegateErr); !strings.Contains(got, "no agent is named before the slash") {
			t.Fatalf("%q: English error does not explain the missing agent: %q", toAgent, got)
		}
		if got := said(i18n.French, delegateErr); !strings.Contains(got, "aucun agent n'est nommé avant le slash") {
			t.Fatalf("%q: French error does not explain the missing agent: %q", toAgent, got)
		}
		if got := said(i18n.English, fanOutErr); strings.Contains(got, `"/"`) || strings.Contains(got, `agent ""`) {
			t.Fatalf("%q: fanout error shows an empty agent name: %q", toAgent, got)
		}
	}
}

func TestSplitAgentRoleTakesTheRoleFromTheSlashOrTheField(t *testing.T) {
	cases := []struct {
		toAgent, role, name, wantRole string
	}{
		{"scripter/research", "", "scripter", "research"},
		{"scripter", "", "scripter", ""},
		{"scripter", "audit", "scripter", "audit"},
		{"scripter/research", "research", "scripter", "research"},
	}
	for _, tc := range cases {
		name, role, err := splitAgentRole(tc.toAgent, tc.role)
		if err != nil || name != tc.name || role != tc.wantRole {
			t.Fatalf("splitAgentRole(%q, %q) = %q, %q, %v; want %q, %q, nil", tc.toAgent, tc.role, name, role, err, tc.name, tc.wantRole)
		}
	}
}

func TestSplitAgentRoleRefusesARoleNamedTwiceWithDifferentValues(t *testing.T) {
	_, _, err := splitAgentRole("scripter/research", "audit")
	if err == nil {
		t.Fatal("a slash role and a role field that differ must be refused, not resolved silently")
	}
	if got := said(i18n.English, err); !strings.Contains(got, "research") || !strings.Contains(got, "audit") {
		t.Fatalf("English error does not name both roles: %q", got)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "research") || !strings.Contains(got, "audit") {
		t.Fatalf("French error does not name both roles: %q", got)
	}
}

func TestSplitAgentRoleRefusesAnEmptyRoleAfterTheSlash(t *testing.T) {
	for _, role := range []string{"", "research"} {
		if _, _, err := splitAgentRole("scripter/", role); err == nil {
			t.Fatalf("splitAgentRole(%q, %q) must refuse the empty role after the slash", "scripter/", role)
		}
	}
}

func TestDelegateAndFanOutRefuseAnEmptyRoleAfterTheSlashBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	_, delegateErr := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/", Task: "lis a",
	})
	if delegateErr == nil {
		t.Fatal("a delegation to an empty role must be refused")
	}
	_, fanOutErr := c.FanOut(t.Context(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/", Tasks: []string{"lis a"},
	})
	if fanOutErr == nil {
		t.Fatal("a fanout to an empty role must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused requests must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if got := said(i18n.English, delegateErr); !strings.Contains(got, "names no role after the slash") {
		t.Fatalf("English error does not explain the empty slash role: %q", got)
	}
	if got := said(i18n.French, delegateErr); !strings.Contains(got, "ne désigne aucun rôle après le slash") {
		t.Fatalf("French error does not explain the empty slash role: %q", got)
	}
}

func TestDelegateRefusesARoleNamedTwiceBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini", "audit": "gum-big"}},
		leadForRoles(), &seeded)

	_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Role: "audit", Task: "lis a",
	})
	if err == nil {
		t.Fatal("a delegation naming two roles must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused delegation must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
}

func TestDelegateRefusesAModelWithoutARoleBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Backend: "cedar", Roles: map[string]string{"research": "gum-mini"}},
		leadForRoles(), &seeded)

	_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Model: "gum-mini", Task: "lis a",
	})
	if err == nil {
		t.Fatal("a model without a worker role must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused delegation must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if got := said(i18n.English, err); !strings.Contains(got, "gum-mini needs a worker role") || !strings.Contains(got, "scripter/<role>") {
		t.Fatalf("English error = %q", got)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "gum-mini demande un rôle de worker") || !strings.Contains(got, "scripter/<rôle>") {
		t.Fatalf("French error = %q", got)
	}
}

func TestRouteAsRolePrefersAReadableDeclarerOverATiedBrokenAgent(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []Agent{
		{Name: "alpha", Backend: "cedar", Tags: []string{"research"}, RolesErr: errUnreadableRoles},
		{Name: "beta", Backend: "cedar", Tags: []string{"research"}, Roles: map[string]string{"research": "gum-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	chosen, session, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "research",
	})
	if err != nil {
		t.Fatalf("a healthy declarer matching the task must win over a tied broken agent: %v", err)
	}
	if chosen != "beta" || session == "" {
		t.Fatalf("route as role chose %q (session %q), want beta", chosen, session)
	}
	if cr.workers[0].Model != "gum-mini" {
		t.Fatalf("routed worker model = %q, want gum-mini", cr.workers[0].Model)
	}
}

func TestRouteAsRoleStillRefusesWithTheCauseWhenOnlyABrokenAgentMatches(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []Agent{
		{Name: "alpha", Backend: "cedar", Tags: []string{"research"}, RolesErr: errUnreadableRoles},
		{Name: "beta", Backend: "cedar", Tags: []string{"report"}, Roles: map[string]string{"research": "gum-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	_, _, err := c.Route(t.Context(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "research",
	})
	if err == nil {
		t.Fatal("a route whose only match has unreadable worker-models must be refused")
	}
	if len(cr.workers) != 0 || len(seeded) != 0 {
		t.Fatalf("refused route must create nothing: specs %d seeded %v", len(cr.workers), seeded)
	}
	if !errors.Is(err, errUnreadableRoles) {
		t.Fatalf("the refusal must carry the cause of the unreadable roles: %v", err)
	}
}

func leadForRoles() Session {
	return Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"}
}

func TestDelegateAsRoleWithoutVendorRefusesTheModelBeforeCreating(t *testing.T) {
	cr := &fakeCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		Agent{Name: "scripter", Roles: map[string]string{"research": "gum-mini"}},
		Session{Name: "lead", Project: "proj", Worktree: "/wt/lead"},
		&seeded)

	_, err := c.Delegate(t.Context(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis",
	})
	if err == nil {
		t.Fatal("a role model with no resolvable vendor must be refused, not started unchecked")
	}
	if cr.spec.Name != "" || len(seeded) != 0 {
		t.Fatalf("refused role must create nothing: spec %q seeded %v", cr.spec.Name, seeded)
	}
	english := said(i18n.English, err)
	if !strings.Contains(english, "as scripter/research (model gum-mini): no backend resolves, so the model cannot be checked") {
		t.Fatalf("English error does not name the agent, role and model without a backend: %q", english)
	}
	if strings.Contains(english, "unknown model") {
		t.Fatalf("English error blames the model although the vendor is what is missing: %q", english)
	}
	if got := said(i18n.French, err); !strings.Contains(got, "en scripter/research (modèle gum-mini) : aucun backend ne se résout, le modèle ne peut donc pas être vérifié") {
		t.Fatalf("French error does not name the agent, role and model without a backend: %q", got)
	}
}
