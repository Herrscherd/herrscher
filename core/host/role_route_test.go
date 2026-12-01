package host

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/trailer"
)

type roleCreator struct {
	specs  []contracts.CreateSession
	vendor []string
	model  []string
}

func (r *roleCreator) CreateCoordinated(_ context.Context, s contracts.CreateSession, vendor, model string) (contracts.Result, error) {
	r.specs = append(r.specs, s)
	r.vendor = append(r.vendor, vendor)
	r.model = append(r.model, model)
	return contracts.DataResult(s.Name), nil
}

func routeCoordinator(cr sessionCreator, roster []agent.Agent, lead state.Session, seeded *[]string) *coordinator {
	profiles := make(map[string]agent.Agent, len(roster))
	for idx := range roster {
		profiles[roster[idx].Name] = roster[idx]
	}
	return newCoordinator(newHostMessages(),
		cr,
		fakeAgents{profiles: profiles, roster: roster},
		&fakeWTC{clean: true},
		fakeSessions{list: []state.Session{lead}},
		&fakeCloser{},
		func(sess, task string) bool {
			*seeded = append(*seeded, sess+"|"+task)
			return true
		},
	)
}

func TestFanOutAsRoleRunsEveryWorkerOnTheMappedModel(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	workers, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/research", Tasks: []string{"lis a", "lis b"},
	})
	if err != nil {
		t.Fatalf("fanout as role: %v", err)
	}
	if len(workers) != 2 || len(cr.specs) != 2 {
		t.Fatalf("fanout must create one worker per task: workers %v specs %d", workers, len(cr.specs))
	}
	for idx := range cr.specs {
		if cr.spec(idx).Agent != "scripter" {
			t.Fatalf("worker %d runs agent %q, want scripter", idx, cr.spec(idx).Agent)
		}
		if cr.vendor[idx] != "codex" || cr.model[idx] != "gpt-mini" {
			t.Fatalf("worker %d vendor/model = %q/%q, want codex/gpt-mini", idx, cr.vendor[idx], cr.model[idx])
		}
	}
}

func (r *roleCreator) spec(idx int) contracts.CreateSession {
	return r.specs[idx]
}

func TestFanOutWithoutRoleLeavesTheModelUnset(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	if _, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter", Tasks: []string{"lis a"},
	}); err != nil {
		t.Fatalf("plain fanout: %v", err)
	}
	if len(cr.model) != 1 || cr.model[0] != "" || cr.vendor[0] != "" {
		t.Fatalf("plain fanout must not take a role model: vendor %v model %v", cr.vendor, cr.model)
	}
}

func TestFanOutAsRoleRefusesAnUnknownRoleBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	_, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/absent", Tasks: []string{"lis a", "lis b"},
	})
	if err == nil {
		t.Fatal("a fanout on an unmapped role must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused fanout must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
}

func TestFanOutAsRoleRefusesMalformedWorkerModelsBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 1, Reason: agent.WorkerModelsInvalidRole}},
		leadForRoles(), &seeded)

	_, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/research", Tasks: []string{"lis a"},
	})
	if err == nil {
		t.Fatal("malformed worker-models must refuse the fanout")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused fanout must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, "worker-models of agent scripter, line 1: a role is lowercase") {
		t.Fatalf("English error does not carry the worker-models cause: %q", got)
	}
}

func TestDelegateAsRoleRefusesARequestedModelThatIsNotTheMappedOne(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	_, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Role: "research", Model: "gpt-big", Task: "lis",
	})
	if err == nil {
		t.Fatal("a requested model other than the mapped one must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused model must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, `model "gpt-big" is not the one mapped to role "research" of agent "scripter", which is "gpt-mini"`) {
		t.Fatalf("English error does not name both models: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.Contains(got, "n'est pas celui mappé au rôle") || !strings.Contains(got, "gpt-big") || !strings.Contains(got, "gpt-mini") {
		t.Fatalf("French error does not name both models: %q", got)
	}
}

func TestDelegateAsRoleAcceptsTheMappedModelWhenItIsRequested(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	if _, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Role: "research", Model: "gpt-mini", Task: "lis",
	}); err != nil {
		t.Fatalf("delegate with the mapped model: %v", err)
	}
	if len(cr.model) != 1 || cr.model[0] != "gpt-mini" {
		t.Fatalf("worker model = %v, want gpt-mini", cr.model)
	}
}

func TestRouteAsRolePicksAmongTheAgentsDeclaringTheRole(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []agent.Agent{
		{Name: "alpha", Backend: "codex", Tags: []string{"report", "summary"}},
		{Name: "beta", Backend: "codex", Tags: []string{"report"}, WorkerModels: map[string]string{"research": "gpt-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	chosen, session, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "report summary",
	})
	if err != nil {
		t.Fatalf("route as role: %v", err)
	}
	if chosen != "beta" || session == "" {
		t.Fatalf("route as role chose %q (session %q), want beta", chosen, session)
	}
	if len(cr.model) != 1 || cr.model[0] != "gpt-mini" || cr.vendor[0] != "codex" {
		t.Fatalf("routed worker vendor/model = %v/%v, want codex/gpt-mini", cr.vendor, cr.model)
	}
}

func TestPlainRouteStillPicksTheBestTaggedAgentWhateverItsRoles(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []agent.Agent{
		{Name: "alpha", Backend: "codex", Tags: []string{"report", "summary"}},
		{Name: "beta", Backend: "codex", Tags: []string{"report"}, WorkerModels: map[string]string{"research": "gpt-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	chosen, _, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Task: "report summary",
	})
	if err != nil {
		t.Fatalf("plain route: %v", err)
	}
	if chosen != "alpha" {
		t.Fatalf("plain route chose %q, want alpha", chosen)
	}
	if cr.model[0] != "" {
		t.Fatalf("plain route must not set a role model: %q", cr.model[0])
	}
}

func TestRouteAsRoleWithoutDeclaringAgentCreatesNothing(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []agent.Agent{
		{Name: "alpha", Backend: "codex", Tags: []string{"report"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	_, _, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "report",
	})
	if err == nil {
		t.Fatal("a role no agent declares must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused route must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, `no agent declares role "research" and matches the task`) {
		t.Fatalf("English error = %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.Contains(got, "aucun agent ne déclare le rôle") || !strings.Contains(got, "research") {
		t.Fatalf("French error = %q", got)
	}
}

func TestRouteAsRoleRefusesAMatchingAgentWhoseWorkerModelsCannotBeRead(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []agent.Agent{
		{Name: "broken", Backend: "codex", Tags: []string{"report"}, WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 3, Reason: agent.WorkerModelsDuplicateRole}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	_, _, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "report",
	})
	if err == nil {
		t.Fatal("a route to an agent with malformed worker-models must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused route must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, "worker-models of agent broken, line 3: this role is already set above") {
		t.Fatalf("English error does not carry the cause: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.HasPrefix(got, "route: ") {
		t.Fatalf("English route refusal must be prefixed by route: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.HasPrefix(got, "routage : ") {
		t.Fatalf("French route refusal must be prefixed by routage : %q", got)
	}
}

func TestFanOutAsRoleRefusesABrokenAgentWithItsOwnPrefix(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 3, Reason: agent.WorkerModelsDuplicateRole}},
		leadForRoles(), &seeded)

	_, err := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/research", Tasks: []string{"lis a"},
	})
	if err == nil {
		t.Fatal("a fanout to an agent with malformed worker-models must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused fanout must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.HasPrefix(got, "fanout: ") || !strings.Contains(got, "worker-models of agent scripter, line 3") {
		t.Fatalf("English fanout refusal must be prefixed by fanout: and carry the cause: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.HasPrefix(got, "diffusion : ") {
		t.Fatalf("French fanout refusal must be prefixed by diffusion : %q", got)
	}
}

func TestDelegateWithoutABackendNamesTheAgentRoleAndModel(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	lead := state.Session{Name: "lead", Project: "proj", Worktree: "/wt/lead"}
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", WorkerModels: map[string]string{"research": "gpt-mini"}},
		lead, &seeded)

	_, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Task: "lis a",
	})
	if err == nil {
		t.Fatal("a delegation to a role without any backend must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused delegation must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.HasPrefix(got, "delegate: ") || !strings.Contains(got, "as scripter/research (model gpt-mini)") {
		t.Fatalf("English refusal must name the agent, role and model: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.Contains(got, "en scripter/research (modèle gpt-mini)") {
		t.Fatalf("French refusal must name the agent, role and model: %q", got)
	}
}

func TestDelegateAndFanOutRefuseAnEmptyAgentNameBeforeCreatingAnything(t *testing.T) {
	for _, toAgent := range []string{"/", "/research"} {
		cr := &roleCreator{}
		var seeded []string
		c := newRoleCoordinator(cr,
			agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
			leadForRoles(), &seeded)

		_, delegateErr := c.Delegate(context.Background(), contracts.DelegateRequest{
			FromSession: "lead", ToAgent: toAgent, Task: "lis a",
		})
		if delegateErr == nil {
			t.Fatalf("%q: a delegation without an agent name must be refused", toAgent)
		}
		_, fanOutErr := c.FanOut(context.Background(), contracts.FanOutRequest{
			FromSession: "lead", ToAgent: toAgent, Tasks: []string{"lis a"},
		})
		if fanOutErr == nil {
			t.Fatalf("%q: a fanout without an agent name must be refused", toAgent)
		}
		if len(cr.specs) != 0 || len(seeded) != 0 {
			t.Fatalf("%q: refused requests must create nothing: specs %d seeded %v", toAgent, len(cr.specs), seeded)
		}
		if got := errorTextIn(newHostMessages(), i18n.English, delegateErr); !strings.Contains(got, "no agent is named before the slash") {
			t.Fatalf("%q: English error does not explain the missing agent: %q", toAgent, got)
		}
		if got := errorTextIn(newHostMessages(), i18n.French, delegateErr); !strings.Contains(got, "aucun agent n'est nommé avant le slash") {
			t.Fatalf("%q: French error does not explain the missing agent: %q", toAgent, got)
		}
		if got := errorTextIn(newHostMessages(), i18n.English, fanOutErr); strings.Contains(got, `"/"`) || strings.Contains(got, `agent ""`) {
			t.Fatalf("%q: fanout error shows an empty agent name: %q", toAgent, got)
		}
	}
}

func TestParseRouteRoleReadsTheRoleAndTheMission(t *testing.T) {
	cases := []struct {
		name, reply, role, mission string
		ok                         bool
	}{
		{"simple", "ok\n⟢ route/research: écris le module", "research", "écris le module", true},
		{"spaced", "⟢ route/ research :   mission espacée  ", "research", "mission espacée", true},
		{"missing colon", "⟢ route/research mission", "", "", false},
		{"empty role", "⟢ route/: mission", "", "", false},
		{"empty mission", "⟢ route/research:", "", "", false},
		{"plain route is not a role route", "⟢ route: research: mission", "", "", false},
		{"not last line", "⟢ route/research: x\ndu texte après", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			role, mission, ok := parseRouteRole(tc.reply)
			if ok != tc.ok || role != tc.role || mission != tc.mission {
				t.Fatalf("parseRouteRole(%q) = %q, %q, %v; want %q, %q, %v", tc.reply, role, mission, ok, tc.role, tc.mission, tc.ok)
			}
		})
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
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, "research") || !strings.Contains(got, "audit") {
		t.Fatalf("English error does not name both roles: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.Contains(got, "research") || !strings.Contains(got, "audit") {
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
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	_, delegateErr := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/", Task: "lis a",
	})
	if delegateErr == nil {
		t.Fatal("a delegation to an empty role must be refused")
	}
	_, fanOutErr := c.FanOut(context.Background(), contracts.FanOutRequest{
		FromSession: "lead", ToAgent: "scripter/", Tasks: []string{"lis a"},
	})
	if fanOutErr == nil {
		t.Fatal("a fanout to an empty role must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused requests must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, delegateErr); !strings.Contains(got, "no role follows it") {
		t.Fatalf("English error does not explain the empty slash role: %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, delegateErr); !strings.Contains(got, "ne désigne aucun rôle après le slash") {
		t.Fatalf("French error does not explain the empty slash role: %q", got)
	}
}

func TestDelegateRefusesARoleNamedTwiceBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini", "audit": "gpt-big"}},
		leadForRoles(), &seeded)

	_, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter/research", Role: "audit", Task: "lis a",
	})
	if err == nil {
		t.Fatal("a delegation naming two roles must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused delegation must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
}

func TestDelegateRefusesAModelWithoutARoleBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)

	_, err := c.Delegate(context.Background(), contracts.DelegateRequest{
		FromSession: "lead", ToAgent: "scripter", Model: "gpt-mini", Task: "lis a",
	})
	if err == nil {
		t.Fatal("a model without a worker role must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused delegation must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, "\"gpt-mini\" needs a worker role") || !strings.Contains(got, "scripter/<role>") {
		t.Fatalf("English error = %q", got)
	}
	if got := errorTextIn(newHostMessages(), i18n.French, err); !strings.Contains(got, "gpt-mini demande un rôle de worker") || !strings.Contains(got, "scripter/<rôle>") {
		t.Fatalf("French error = %q", got)
	}
}

func TestRouteAsRolePrefersAReadableDeclarerOverATiedBrokenAgent(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []agent.Agent{
		{Name: "alpha", Backend: "codex", Tags: []string{"research"}, WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 1, Reason: agent.WorkerModelsInvalidRole}},
		{Name: "beta", Backend: "codex", Tags: []string{"research"}, WorkerModels: map[string]string{"research": "gpt-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	chosen, session, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "research",
	})
	if err != nil {
		t.Fatalf("a healthy declarer matching the task must win over a tied broken agent: %v", err)
	}
	if chosen != "beta" || session == "" {
		t.Fatalf("route as role chose %q (session %q), want beta", chosen, session)
	}
	if cr.model[0] != "gpt-mini" {
		t.Fatalf("routed worker model = %q, want gpt-mini", cr.model[0])
	}
}

func TestRouteAsRoleStillRefusesWithTheCauseWhenOnlyABrokenAgentMatches(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	roster := []agent.Agent{
		{Name: "alpha", Backend: "codex", Tags: []string{"research"}, WorkerModelsErr: &agent.WorkerModelsError{Path: "worker-models", Line: 1, Reason: agent.WorkerModelsInvalidRole}},
		{Name: "beta", Backend: "codex", Tags: []string{"report"}, WorkerModels: map[string]string{"research": "gpt-mini"}},
	}
	c := routeCoordinator(cr, roster, leadForRoles(), &seeded)

	_, _, err := c.Route(context.Background(), contracts.RouteRequest{
		FromSession: "lead", Role: "research", Task: "research",
	})
	if err == nil {
		t.Fatal("a route whose only match has unreadable worker-models must be refused")
	}
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused route must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if got := errorTextIn(newHostMessages(), i18n.English, err); !strings.Contains(got, "worker-models of agent alpha, line 1") {
		t.Fatalf("English error does not carry the cause: %q", got)
	}
}

func TestRosterReportsTheCauseOfUnreadableWorkerRoles(t *testing.T) {
	root := t.TempDir()
	store := agent.NewStore(root)
	broken, err := store.Create(agent.CreateSpec{Name: "broken", Backend: "codex"})
	if err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}
	if _, err = store.Create(agent.CreateSpec{Name: "scripter", Backend: "codex"}); err != nil {
		t.Fatalf("seed scripter: %v", err)
	}

	causes := unreadableCauses(t, root, i18n.English)
	if len(causes) != 1 || !strings.Contains(causes["broken"], "worker-models of agent broken") {
		t.Fatalf("unreadable causes = %v, want exactly the broken agent", causes)
	}
}

func TestRosterAgentsListsOneRowPerReadableRole(t *testing.T) {
	root := t.TempDir()
	store := agent.NewStore(root)
	scripter, err := store.Create(agent.CreateSpec{Name: "scripter", Backend: "codex", Tags: []string{"script"}})
	if err != nil {
		t.Fatalf("seed scripter: %v", err)
	}
	if err = os.WriteFile(filepath.Join(scripter.Home, "worker-models"), []byte("research=gpt-mini\naudit=gpt-big\n"), 0o644); err != nil {
		t.Fatalf("write worker-models: %v", err)
	}
	broken, err := store.Create(agent.CreateSpec{Name: "broken", Backend: "codex"})
	if err != nil {
		t.Fatalf("seed broken: %v", err)
	}
	if err = os.Mkdir(filepath.Join(broken.Home, "worker-models"), 0o755); err != nil {
		t.Fatalf("make unreadable worker-models: %v", err)
	}

	var rows []contracts.AgentInfo
	for _, row := range NewRoster(root).Agents() {
		if row.Name == "scripter" || row.Name == "broken" {
			rows = append(rows, row)
		}
	}
	want := []contracts.AgentInfo{
		{Name: "broken", Backend: "codex"},
		{Name: "scripter", Backend: "codex", Tags: []string{"script"}},
		{Name: "scripter", Backend: "codex", Tags: []string{"script"}, Role: "audit", Model: "gpt-big"},
		{Name: "scripter", Backend: "codex", Tags: []string{"script"}, Role: "research", Model: "gpt-mini"},
	}
	if len(rows) != len(want) {
		t.Fatalf("roster rows = %+v, want %+v", rows, want)
	}
	for idx := range want {
		if rows[idx].Name != want[idx].Name || rows[idx].Role != want[idx].Role || rows[idx].Model != want[idx].Model {
			t.Fatalf("row %d = %+v, want %+v", idx, rows[idx], want[idx])
		}
	}
}

func TestDriverRoutesARoleTrailerWithItsRole(t *testing.T) {
	rc := &recordingCoord{}
	d := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: rc}
	d.maybeCoordinate(context.Background(), "voici mon plan\n⟢ route/research: un module réseau")
	if len(rc.routes) != 1 {
		t.Fatalf("Route calls = %d, want 1", len(rc.routes))
	}
	if rc.routes[0].Role != "research" || rc.routes[0].Task != "un module réseau" {
		t.Fatalf("Route req = %+v, want role research and the mission", rc.routes[0])
	}
}

func TestDriverKeepsThePlainRouteTrailerWithoutRole(t *testing.T) {
	rc := &recordingCoord{}
	d := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: rc}
	d.maybeCoordinate(context.Background(), "voici mon plan\n⟢ route: un module réseau")
	if len(rc.routes) != 1 || rc.routes[0].Role != "" || rc.routes[0].Task != "un module réseau" {
		t.Fatalf("plain route req = %+v, want no role", rc.routes)
	}
}

func TestDriverPassesTheAgentAndItsRoleRawToTheCoordinator(t *testing.T) {
	rc := &recordingCoord{}
	d := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: rc}
	d.maybeCoordinate(context.Background(), "je délègue.\n⟢ delegate: scripter/research "+trailer.Separator+" lis le dépôt")
	if len(rc.delegates) != 1 {
		t.Fatalf("Delegate calls = %d, want 1", len(rc.delegates))
	}
	if got := rc.delegates[0]; got.ToAgent != "scripter/research" || got.Role != "" || got.Task != "lis le dépôt" {
		t.Fatalf("Delegate req = %+v, want the raw agent/role and no role field", got)
	}
}

func TestDriverPassesTheRoleOfAFanOutRawToTheCoordinator(t *testing.T) {
	rc := &recordingCoord{}
	d := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: rc}
	d.maybeCoordinate(context.Background(), "je lance.\n⟢ fanout: scripter/research "+trailer.Separator+" a ;; b")
	if len(rc.fanouts) != 1 {
		t.Fatalf("FanOut calls = %d, want 1", len(rc.fanouts))
	}
	if got := rc.fanouts[0]; got.ToAgent != "scripter/research" || got.Role != "" || len(got.Tasks) != 2 {
		t.Fatalf("FanOut req = %+v, want the raw agent/role, no role field, two tasks", got)
	}
}

func TestDriverRefusesAnEmptySlashRoleBeforeCreatingAnything(t *testing.T) {
	cr := &roleCreator{}
	var seeded []string
	c := newRoleCoordinator(cr,
		agent.Agent{Name: "scripter", Backend: "codex", WorkerModels: map[string]string{"research": "gpt-mini"}},
		leadForRoles(), &seeded)
	var shown []contracts.Event
	d := &sessionDriver{
		messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: c,
		emitTap: func(ev contracts.Event) { shown = append(shown, ev) },
	}

	ev := d.maybeCoordinate(context.Background(), "je délègue.\n⟢ delegate: scripter/ "+trailer.Separator+" lis le dépôt")
	if ev == nil || ev.Kind != "delegate_failed" || !strings.Contains(ev.Summary, "no role follows it") {
		t.Fatalf("delegate to scripter/ = %+v, want a delegate_failed event that names the empty slash", ev)
	}
	d.maybeCoordinate(context.Background(), "je lance.\n⟢ fanout: scripter/ "+trailer.Separator+" a ;; b")
	if len(cr.specs) != 0 || len(seeded) != 0 {
		t.Fatalf("refused trailers must create nothing: specs %d seeded %v", len(cr.specs), seeded)
	}
	if !statusTextContains(shown, "no role follows it") {
		t.Fatalf("the refused fanout does not show the empty slash in any status event: %+v", shown)
	}
}

func TestDriverRefusesAMalformedRouteTrailerVisibly(t *testing.T) {
	for _, reply := range []string{"⟢ route/: m", "⟢ route/research", "⟢ route/research:"} {
		rc := &recordingCoord{}
		var shown []contracts.Event
		d := &sessionDriver{
			messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "lead", coordinator: rc,
			emitTap: func(ev contracts.Event) { shown = append(shown, ev) },
		}
		d.maybeCoordinate(context.Background(), "voici.\n"+reply)
		if len(rc.routes) != 0 {
			t.Fatalf("%q: Route calls = %d, want 0", reply, len(rc.routes))
		}
		if !statusTextIs(shown, d.hostText("coordination.route_malformed", nil)) {
			t.Fatalf("%q: no visible route_malformed status in %+v", reply, shown)
		}
	}
}

func statusTextContains(events []contracts.Event, fragment string) bool {
	for i := range events {
		if strings.Contains(events[i].Text, fragment) {
			return true
		}
	}
	return false
}

func statusTextIs(events []contracts.Event, text string) bool {
	for i := range events {
		if events[i].Text == text {
			return true
		}
	}
	return false
}
