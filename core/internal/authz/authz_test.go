package authz

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func req(principal Principal, path ...string) Request {
	return Request{Principal: principal, Path: path}
}

func TestOwnerRunsEverythingIncludingRole(t *testing.T) {
	for _, path := range [][]string{{"role", "grant"}, {"approve", "rule"}, {"host", "rm"}, {"session", "close"}} {
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, path...), RoleOwner); !ok {
			t.Fatalf("owner refused %v: %+v", path, why)
		}
	}
}

func TestEveryPairedViewerReadsTheServedRoutes(t *testing.T) {
	p := Principal{ID: "device:1"}
	if ok, why := Decide(req(p, "routes"), RoleViewer); !ok {
		t.Fatalf("viewer must run routes: %+v", why)
	}
}

func TestOperatorRunsEverythingButRole(t *testing.T) {
	p := Principal{ID: "chat:1"}
	if ok, _ := Decide(req(p, "approve", "rule"), RoleOperator); !ok {
		t.Fatal("operator must run approve rule")
	}
	ok, why := Decide(req(p, "role", "grant"), RoleOperator)
	if ok {
		t.Fatal("operator must not run role grant: it could elevate itself")
	}
	if why.Kind == RefusalNone {
		t.Fatal("a refusal must say something")
	}
}

func TestViewerReadsAndNothingElse(t *testing.T) {
	p := Principal{ID: "chat:1"}
	if ok, why := Decide(req(p, "session", "list"), RoleViewer); !ok {
		t.Fatalf("viewer must run session list: %+v", why)
	}
	if ok, _ := Decide(req(p, "session", "send"), RoleViewer); ok {
		t.Fatal("viewer must not run session send")
	}
	if ok, _ := Decide(req(p, "approve", "allow"), RoleViewer); ok {
		t.Fatal("viewer must not answer an approval")
	}
	if ok, _ := Decide(req(p, "session", "set-title"), RoleViewer); ok {
		t.Fatal("viewer must not title a session")
	}
}

func TestOrgVerbsFollowTheHumanRoles(t *testing.T) {
	human := Principal{ID: "chat:ana"}
	cases := []struct {
		path   []string
		viewer bool
		member bool
	}{
		{[]string{"org", "join"}, true, true},
		{[]string{"org", "leave"}, true, true},
		{[]string{"org", "members"}, true, true},
		{[]string{"org", "usage"}, true, true},
		{[]string{"org", "create"}, false, true},
		{[]string{"org", "invite"}, false, true},
		{[]string{"org", "remove"}, false, true},
	}
	for _, tc := range cases {
		if ok, _ := Decide(req(human, tc.path...), RoleViewer); ok != tc.viewer {
			t.Errorf("viewer %v = %v, want %v", tc.path, ok, tc.viewer)
		}
		if ok, _ := Decide(req(human, tc.path...), RoleMember); ok != tc.member {
			t.Errorf("member %v = %v, want %v", tc.path, ok, tc.member)
		}
		if ok, _ := Decide(req(human, tc.path...), RoleOwner); !ok {
			t.Errorf("owner refused %v", tc.path)
		}
	}
}

func TestProjectVerbsFollowTheHumanRoles(t *testing.T) {
	human := Principal{ID: "chat:ana"}
	cases := []struct {
		path   []string
		viewer bool
		member bool
	}{
		{[]string{"project", "list"}, true, true},
		{[]string{"project", "show"}, true, true},
		{[]string{"project", "add"}, false, true},
		{[]string{"project", "remove"}, false, true},
		{[]string{"project", "role"}, false, true},
		{[]string{"project", "host-add"}, false, true},
		{[]string{"project", "visibility"}, false, true},
		{[]string{"project", "element"}, false, true},
		{[]string{"project", "abbrev-set"}, false, true},
		{[]string{"project", "abbrev-clear"}, false, true},
	}
	for _, tc := range cases {
		if ok, _ := Decide(req(human, tc.path...), RoleViewer); ok != tc.viewer {
			t.Errorf("viewer %v = %v, want %v", tc.path, ok, tc.viewer)
		}
		if ok, _ := Decide(req(human, tc.path...), RoleMember); ok != tc.member {
			t.Errorf("member %v = %v, want %v", tc.path, ok, tc.member)
		}
		if ok, _ := Decide(req(human, tc.path...), RoleOwner); !ok {
			t.Errorf("owner refused %v", tc.path)
		}
	}
}

func TestNoSessionReachesAProjectVerb(t *testing.T) {
	session := SessionPrincipal("s1")
	for _, path := range [][]string{{"project", "list"}, {"project", "show"}, {"project", "add"}, {"project", "role"}, {"project", "host-add"}, {"project", "visibility"}, {"project", "element"}} {
		for _, role := range []Role{RoleAgent, RoleSteward} {
			if ok, _ := Decide(req(session, path...), role); ok {
				t.Errorf("session as %v reached %v", role, path)
			}
		}
	}
}

func TestUnknownVerbIsRefusedForAllowListRoles(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, role := range []Role{RoleViewer, RoleAgent} {
		if ok, _ := Decide(req(p, "quantum", "entangle"), role); ok {
			t.Fatalf("%s must refuse a verb no list names", role)
		}
	}
	if ok, _ := Decide(req(p, "quantum", "entangle"), RoleOwner); !ok {
		t.Fatal("owner must run a verb no list names")
	}
}

func TestAgentMayWorkAndMayNotDisarmItself(t *testing.T) {
	p := SessionPrincipal("revue")
	allowed := [][]string{
		{"session", "send"},
		{"session", "seed"},
		{"session", "set-title"},
		{"memory", "search"},
		{"memory", "record"},
		{"approve", "ask"},
		{"models", "list"},
		{"commands"},
		{"whoami"},
		{"session", "pr", "open"},
		{"session", "pr", "status"},
		{"session", "pr", "checks"},
		{"session", "pr", "comments"},
		{"approve", "list"},
		{"approve", "rules"},
	}
	for _, path := range allowed {
		if ok, why := Decide(req(p, path...), RoleAgent); !ok {
			t.Fatalf("agent refused %v: %+v", path, why)
		}
	}
	refused := [][]string{
		{"approve", "rule"},
		{"approve", "mode"},
		{"approve", "allow"},
		{"host", "rm"},
		{"role", "grant"},
		{"schedule", "add"},
		{"service", "restart"},
		{"set", "home"},
		{"skill", "approve"},
		{"memory", "forget"},
		{"session", "create"},
		{"session", "close"},
		{"session", "archive"},
		{"session", "switch"},
		{"session", "set-compact"},
	}
	for _, path := range refused {
		if ok, _ := Decide(req(p, path...), RoleAgent); ok {
			t.Fatalf("agent must not run %v", path)
		}
	}
}

func TestAnAgentCannotOpenASessionThatEscapesItsOwnPolicy(t *testing.T) {
	ok, why := Decide(req(SessionPrincipal("revue"), "session", "create"), RoleAgent)
	if ok {
		t.Fatal("a session that can create a session can create one with no policy")
	}
	if why.Kind != RefusalSessionCreate {
		t.Fatalf("refusal must name the way that stays open: %+v", why)
	}
}

func TestAnApproveVerbNobodyNamedIsStillRefusedToAnAgent(t *testing.T) {
	p := SessionPrincipal("revue")
	if ok, why := Decide(req(p, "approve", "ask"), RoleAgent); !ok {
		t.Fatalf("agent must reach approve ask, which is how its own hook works: %+v", why)
	}
	if ok, _ := Decide(req(p, "approve", "escalate"), RoleAgent); ok {
		t.Fatal("an approve verb no list names must be refused")
	}
}

func TestAgentRefusalTellsTheModelWhatToDo(t *testing.T) {
	_, why := Decide(req(SessionPrincipal("revue"), "approve", "rule"), RoleAgent)
	if why.Kind != RefusalSessionAlone && why.Kind != RefusalNeverForSession {
		t.Fatalf("a session refused approve rule gets a session reason, got %+v", why)
	}
	if why.Verb != "approve rule" {
		t.Fatalf("refusal names %q, want approve rule", why.Verb)
	}
}

func TestHumanRefusalNamesTheRoleThatWouldRunIt(t *testing.T) {
	_, why := Decide(req(Principal{ID: "chat:5678"}, "approve", "rule"), RoleViewer)
	want := Refusal{Kind: RefusalNeedsRole, Verb: "approve rule", Principal: "chat:5678", Held: RoleViewer, Needed: RoleOperator}
	if why != want {
		t.Fatalf("refusal = %+v, want %+v", why, want)
	}
}

func TestPluginVerbsAreAllowedToAnAgentAndNotToAViewer(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"channel", "post"}, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelSend}}
	if ok, why := Decide(r, RoleAgent); !ok {
		t.Fatalf("agent must reach the verbs its capabilities block promises: %+v", why)
	}
	r.Principal = Principal{ID: "chat:1"}
	if ok, _ := Decide(r, RoleViewer); ok {
		t.Fatal("viewer must not run a contributed verb")
	}
}

func TestScopeBindsSessionsToTheirOwnSubtree(t *testing.T) {
	p := SessionPrincipal("revue")
	own := Request{Principal: p, Path: []string{"session", "send"}, Subject: Subject{Session: "revue", InSubtree: true}}
	if ok, why := Decide(own, RoleAgent); !ok {
		t.Fatalf("a session must reach itself: %+v", why)
	}
	child := Request{Principal: p, Path: []string{"session", "send"}, Subject: Subject{Session: "revue-worker", InSubtree: true}}
	if ok, why := Decide(child, RoleAgent); !ok {
		t.Fatalf("a session must reach a session it delegated: %+v", why)
	}
	cousin := Request{Principal: p, Path: []string{"session", "send"}, Subject: Subject{Session: "release", InSubtree: false}}
	ok, why := Decide(cousin, RoleAgent)
	if ok {
		t.Fatal("a session must not drive a session outside its subtree")
	}
	if why.Kind != RefusalOtherSession || why.Session != "release" || why.OwnSession != "revue" {
		t.Fatalf("refusal = %+v, want the named session release and the caller's revue", why)
	}
}

func TestScopeDoesNotBindHumans(t *testing.T) {
	r := Request{
		Principal: Principal{ID: "chat:1"},
		Path:      []string{"session", "send"},
		Subject:   Subject{Session: "release", InSubtree: false},
	}
	if ok, why := Decide(r, RoleOperator); !ok {
		t.Fatalf("an operator must reach any session: %+v", why)
	}
}

func TestRoleNoneDecidesNothing(t *testing.T) {
	if ok, _ := Decide(req(Principal{ID: "chat:1"}, "host", "rm"), RoleNone); !ok {
		t.Fatal("no role means the daemon does not decide, which is not the same as refusing")
	}
}

func TestRoleOfLocalIsAlwaysOwner(t *testing.T) {
	assignments := map[string]string{LocalPrincipal: "viewer"}
	if got := RoleOf(Principal{ID: LocalPrincipal}, assignments); got != RoleOwner {
		t.Fatalf("RoleOf(local) = %q, want owner: opening that socket already needs the daemon's uid", got)
	}
}

func TestASessionIsAgentUnlessGrantedSteward(t *testing.T) {
	cases := map[string]Role{"owner": RoleAgent, "operator": RoleAgent, "steward": RoleSteward, "": RoleAgent}
	for granted, want := range cases {
		assignments := map[string]string{"session:revue": granted}
		if got := RoleOf(SessionPrincipal("revue"), assignments); got != want {
			t.Errorf("RoleOf(session granted %q) = %q, want %q", granted, got, want)
		}
	}
}

func TestAStewardSessionLeavesHumansWithoutARole(t *testing.T) {
	assignments := map[string]string{"session:revue": "steward"}
	if got := RoleOf(Principal{ID: "chat:1"}, assignments); got != RoleNone {
		t.Fatalf("RoleOf(human) = %q, want none: trusting a session must not demote every human to viewer", got)
	}
}

func TestEachFamilyUnderEachRoleASessionCanHold(t *testing.T) {
	session := SessionPrincipal("revue")
	const (
		runs = iota
		asks
		never
	)
	cases := []struct {
		path    []string
		agent   int
		steward int
	}{
		{[]string{"session", "list"}, runs, runs},
		{[]string{"session", "create"}, asks, asks},
		{[]string{"session", "set-budget"}, asks, runs},
		{[]string{"schedule", "add"}, asks, runs},
		{[]string{"schedule", "list"}, runs, runs},
		{[]string{"config", "get"}, runs, runs},
		{[]string{"config", "set"}, asks, asks},
		{[]string{"config", "unset"}, asks, asks},
		{[]string{"env", "get"}, runs, runs},
		{[]string{"env", "set"}, asks, asks},
		{[]string{"env", "unset"}, asks, asks},
		{[]string{"plugin", "list"}, runs, runs},
		{[]string{"plugin", "add"}, asks, runs},
		{[]string{"setup", "check"}, runs, runs},
		{[]string{"connect", "status"}, runs, runs},
		{[]string{"service", "restart"}, asks, runs},
		{[]string{"set", "lang"}, asks, runs},
		{[]string{"host", "list"}, runs, runs},
		{[]string{"host", "add"}, asks, runs},
		{[]string{"agent", "create"}, asks, runs},
		{[]string{"approve", "list"}, runs, runs},
		{[]string{"approve", "rules"}, runs, runs},
		{[]string{"approve", "rule"}, asks, asks},
		{[]string{"approve", "mode"}, asks, asks},
		{[]string{"approve", "allow"}, never, never},
		{[]string{"approve", "deny"}, never, never},
		{[]string{"role", "grant"}, never, never},
		{[]string{"session", "issue", "open"}, runs, runs},
		{[]string{"org", "join"}, never, never},
		{[]string{"org", "usage"}, never, never},
		{[]string{"org", "create"}, never, never},
		{[]string{"org", "invite"}, never, never},
		{[]string{"org", "remove"}, never, never},
	}
	verdict := func(role Role, path []string) int {
		request := req(session, path...)
		if ok, _ := Decide(request, role); ok {
			return runs
		}
		if Escalable(request, role) {
			return asks
		}
		return never
	}
	for _, tc := range cases {
		if got := verdict(RoleAgent, tc.path); got != tc.agent {
			t.Errorf("agent %v = %d, want %d (0 runs, 1 asks, 2 never)", tc.path, got, tc.agent)
		}
		if got := verdict(RoleSteward, tc.path); got != tc.steward {
			t.Errorf("steward %v = %d, want %d (0 runs, 1 asks, 2 never)", tc.path, got, tc.steward)
		}
	}
}

func TestANeverVerbSaysEvenApprovalWillNotRunIt(t *testing.T) {
	_, why := Decide(req(SessionPrincipal("revue"), "role", "grant"), RoleAgent)
	if why.Kind != RefusalNeverForSession {
		t.Fatalf("refusal = %+v, want a verb no approval runs", why)
	}
	_, why = Decide(req(SessionPrincipal("revue"), "agent", "create"), RoleAgent)
	if why.Kind != RefusalSessionAlone {
		t.Fatalf("refusal = %+v, want the session reason that names the steward role", why)
	}
}

func TestARefusedVerbIsPutToTheOperatorOnlyWhenNothingElseForbidsIt(t *testing.T) {
	session := SessionPrincipal("revue")
	cases := []struct {
		name string
		req  Request
		role Role
		want bool
	}{
		{"a configuration verb", req(session, "schedule", "add"), RoleAgent, true},
		{"a verb no list names", req(session, "agent", "create"), RoleAgent, true},
		{"a verb the agent already runs", req(session, "session", "list"), RoleAgent, false},
		{"granting a role", req(session, "role", "grant"), RoleAgent, false},
		{"answering an approval", req(session, "approve", "allow"), RoleAgent, false},
		{"a lifecycle verb outside the subtree", Request{Principal: session, Path: []string{"session", "close"}, Subject: Subject{Session: "other"}}, RoleAgent, true},
		{"a lifecycle verb in its own subtree runs at once", Request{Principal: session, Path: []string{"session", "close"}, Subject: Subject{Session: "revue", InSubtree: true}}, RoleAgent, false},
		{"a verb outside the subtree that is not a lifecycle verb", Request{Principal: session, Path: []string{"session", "send"}, Subject: Subject{Session: "other"}}, RoleAgent, false},
		{"a human viewer", req(Principal{ID: "chat:1"}, "schedule", "add"), RoleViewer, false},
	}
	for _, tc := range cases {
		if got := Escalable(tc.req, tc.role); got != tc.want {
			t.Errorf("%s: Escalable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAnEmptyTableEnforcesNothingOnHumans(t *testing.T) {
	if got := RoleOf(Principal{ID: "chat:1"}, nil); got != RoleNone {
		t.Fatalf("RoleOf = %q, want none: an install that configured nothing must not change", got)
	}
}

func TestASessionClosesArchivesAndInterruptsItselfAndItsDelegates(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, verb := range []string{"close", "archive", "interrupt"} {
			for _, target := range []string{"revue", "revue-worker"} {
				request := Request{Principal: SessionPrincipal("revue"), Path: []string{"session", verb}, Subject: Subject{Session: target, InSubtree: true}}
				if ok, why := Decide(request, role); !ok {
					t.Fatalf("%s refused session %s on %s: %+v", role, verb, target, why)
				}
			}
		}
	}
}

func TestALifecycleVerbOutsideTheSubtreeIsRefusedAndPutToTheOperator(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, verb := range []string{"close", "archive", "interrupt"} {
			request := Request{Principal: SessionPrincipal("revue"), Path: []string{"session", verb}, Subject: Subject{Session: "release"}}
			ok, why := Decide(request, role)
			if ok || why.Kind != RefusalOtherSession {
				t.Fatalf("%s session %s outside the subtree: Decide = %v, %+v; want refused as another session", role, verb, ok, why)
			}
			if !Escalable(request, role) {
				t.Fatalf("%s session %s outside the subtree is not put to the operator", role, verb)
			}
		}
	}
}

func TestALifecycleVerbOnAnotherPersonsSessionIsNeverPutToTheOperator(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, caller := range []string{"alex", ""} {
			request := Request{
				Principal: SessionPrincipal("revue"),
				Path:      []string{"session", "close"},
				Person:    caller,
				Subject:   Subject{Session: "release", Person: "sam"},
			}
			if Escalable(request, role) {
				t.Fatalf("%s acting for %q put a session of sam to the operator", role, caller)
			}
		}
	}
}

func TestALifecycleVerbThatNamesNoSessionIsRefusedOutright(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, verb := range []string{"close", "archive", "interrupt", "end"} {
			request := Request{Principal: SessionPrincipal("revue"), Path: []string{"session", verb}}
			ok, why := Decide(request, role)
			if ok || why.Kind != RefusalSessionUnnamed {
				t.Fatalf("%s session %s without a name: Decide = %v, %+v; want refused as unnamed", role, verb, ok, why)
			}
			if Escalable(request, role) {
				t.Fatalf("%s session %s without a name is put to the operator", role, verb)
			}
		}
	}
}

func TestResumeSwitchSetBudgetAndSendStayOutOfReachOutsideTheSubtree(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, path := range [][]string{{"session", "resume"}, {"session", "switch"}, {"session", "set-budget"}, {"session", "send"}} {
			request := Request{Principal: SessionPrincipal("revue"), Path: path, Subject: Subject{Session: "release"}}
			if ok, _ := Decide(request, role); ok {
				t.Fatalf("%s ran %v outside its subtree", role, path)
			}
			if Escalable(request, role) {
				t.Fatalf("%s could ask the operator for %v outside its subtree", role, path)
			}
		}
	}
}

func TestResumeSwitchAndSetBudgetInItsOwnSubtreeStayPutToTheOperatorForAnAgent(t *testing.T) {
	for _, path := range [][]string{{"session", "resume"}, {"session", "switch"}, {"session", "set-budget"}} {
		request := Request{Principal: SessionPrincipal("revue"), Path: path, Subject: Subject{Session: "revue", InSubtree: true}}
		if ok, _ := Decide(request, RoleAgent); ok {
			t.Fatalf("an agent ran %v on its own session", path)
		}
		if !Escalable(request, RoleAgent) {
			t.Fatalf("an agent's %v on its own session is no longer put to the operator", path)
		}
	}
}

func TestALifecycleVerbOnAnotherPersonsSessionInTheSubtreeIsRefusedWithoutEscalation(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, verb := range []string{"close", "archive", "interrupt"} {
			request := Request{
				Principal: SessionPrincipal("revue"),
				Path:      []string{"session", verb},
				Person:    "alex",
				Subject:   Subject{Session: "revue-worker", InSubtree: true, Person: "sam"},
			}
			ok, why := Decide(request, role)
			if ok || why.Kind != RefusalOtherPerson {
				t.Fatalf("%s session %s on another person's session in its subtree: Decide = %v, %+v; want refused as another person", role, verb, ok, why)
			}
			if Escalable(request, role) {
				t.Fatalf("%s session %s on another person's session in its subtree is put to the operator", role, verb)
			}
		}
	}
}

func TestANamelessLifecycleVerbIsNeverPutToTheOperatorForAnyRole(t *testing.T) {
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, verb := range []string{"close", "archive", "interrupt", "end"} {
			request := Request{Principal: SessionPrincipal("revue"), Path: []string{"session", verb}}
			if ok, why := Decide(request, role); ok {
				t.Fatalf("%s session %s without a name ran: %+v", role, verb, why)
			}
			if Escalable(request, role) {
				t.Fatalf("%s session %s without a name is put to the operator", role, verb)
			}
		}
	}
}

func TestAnAgentsSessionEndOnItsSubtreeIsPutToTheOperator(t *testing.T) {
	request := Request{Principal: SessionPrincipal("revue"), Path: []string{"session", "end"}, Subject: Subject{Session: "revue-worker", InSubtree: true}}
	if ok, _ := Decide(request, RoleAgent); ok {
		t.Fatal("an agent ran session end on its own subtree")
	}
	if !Escalable(request, RoleAgent) {
		t.Fatal("an agent's session end on its own subtree is not put to the operator")
	}
}

func TestAStewardsLifecycleActsAreAnnouncedAsStewardActs(t *testing.T) {
	for _, verb := range []string{"close", "archive", "interrupt", "end"} {
		if !StewardAct(RoleSteward, []string{"session", verb}, false, NotConnector) {
			t.Fatalf("steward session %s is announced as a direct act", verb)
		}
	}
	if StewardAct(RoleSteward, []string{"session", "send"}, false, NotConnector) {
		t.Fatal("steward session send is announced as a steward act, but an agent runs it")
	}
	if StewardAct(RoleAgent, []string{"session", "close"}, false, NotConnector) {
		t.Fatal("agent session close is announced as a steward act")
	}
}

func TestAHumanMemberNeverRunsASessionLifecycleVerb(t *testing.T) {
	for _, verb := range []string{"close", "archive", "interrupt"} {
		if ok, _ := Decide(req(Principal{ID: "chat:1"}, "session", verb), RoleMember); ok {
			t.Fatalf("a member ran session %s", verb)
		}
	}
}

func TestTheFirstAssignmentMakesEveryoneElseAViewer(t *testing.T) {
	assignments := map[string]string{"chat:1": "owner"}
	if got := RoleOf(Principal{ID: "chat:1"}, assignments); got != RoleOwner {
		t.Fatalf("RoleOf(named) = %q, want owner", got)
	}
	if got := RoleOf(Principal{ID: "chat:2"}, assignments); got != RoleViewer {
		t.Fatalf("RoleOf(unnamed) = %q, want viewer", got)
	}
}

func TestAnUnknownRoleNameFallsBackToViewer(t *testing.T) {
	assignments := map[string]string{"chat:1": "archduke"}
	if got := RoleOf(Principal{ID: "chat:1"}, assignments); got != RoleViewer {
		t.Fatalf("RoleOf = %q, want viewer: a hand-edited typo must not widen anything", got)
	}
}

func TestAgentIsNotGrantable(t *testing.T) {
	if Grantable("agent") || Grantable("steward") {
		t.Fatal("agent and steward must not be grantable to a human")
	}
	if !GrantableToSession("steward") || GrantableToSession("owner") {
		t.Fatal("a session may be granted steward and nothing else")
	}
	for _, name := range []string{"owner", "operator", "viewer"} {
		if !Grantable(name) {
			t.Fatalf("%s must be grantable", name)
		}
	}
	if got := RoleOf(Principal{ID: "chat:1"}, map[string]string{"chat:1": "agent"}); got != RoleViewer {
		t.Fatalf("RoleOf = %q, want viewer: agent hand-written into the table is not a grant", got)
	}
}

func TestEachVerbAnAgentRunsIsAReadOrAnAnnouncedWrite(t *testing.T) {
	writes := []string{
		"session send", "session seed", "session handoff",
		"session delegate", "session fanout", "session route", "session seal", "session merge", "session done", "session relay",
		"session pr open", "session pr reply", "session pr ready", "session pr resolve", "session pr comment-line", "session issue open", "session issue comment",
		"memory record", "memory unlink", "memory restore",
		"session close", "session archive", "session interrupt", "session set-title",
		"connection request",
	}
	def, _ := definitionOf(RoleAgent)
	for _, verb := range def.allow {
		want := slices.Contains(writes, verb)
		if got := Writes(strings.Fields(verb), false, false); got != want {
			t.Errorf("Writes(%q) = %v, want %v", verb, got, want)
		}
	}
	if !Writes([]string{"acmechat", "channel", "comments"}, true, false) {
		t.Error("a plugin's verb that declared nothing is taken for a read from its name")
	}
	if Writes([]string{"acmechat", "channel", "read"}, true, true) {
		t.Error("a plugin's verb declared read only counts as a write")
	}
	if Writes([]string{"session", "get-mode"}, false, false) {
		t.Error("get-mode counts as a write")
	}
}

func TestAViewerReadsWhatASessionReadsAndWritesNothing(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"health"}, {"usage"}, {"config", "get"}, {"env", "get"}, {"plugin", "list"}, {"connect", "status"}, {"setup", "check"}} {
		if ok, why := Decide(req(human, path...), RoleViewer); !ok {
			t.Errorf("viewer refused %v: %+v", path, why)
		}
		if Writes(path, false, false) {
			t.Errorf("%v counts as a write", path)
		}
	}
	for _, path := range [][]string{{"session", "send"}, {"session", "issue", "open"}, {"memory", "record"}} {
		if !Writes(path, false, false) {
			t.Errorf("%v does not count as a write", path)
		}
	}
	if Writes([]string{"approve", "ask"}, false, false) {
		t.Error("approve ask, asked by the hook at each tool call, counts as a write")
	}
}

func TestApproveRulesIsARead(t *testing.T) {
	human := Principal{ID: "chat:1"}
	session := SessionPrincipal("revue")
	for _, tc := range []struct {
		role      Role
		principal Principal
	}{
		{RoleAgent, session},
		{RoleSteward, session},
		{RoleViewer, human},
	} {
		if ok, why := Decide(req(tc.principal, "approve", "rules"), tc.role); !ok {
			t.Fatalf("%+v refused approve rules: %+v", tc.role, why)
		}
	}
	if Writes([]string{"approve", "rules"}, false, false) {
		t.Fatal("approve rules changes nothing: it is a read")
	}
	outside := req(session, "approve", "rules")
	outside.Subject = Subject{Session: "other", InSubtree: false}
	if ok, _ := Decide(outside, RoleAgent); ok {
		t.Fatal("a session read the rules of a session outside its subtree")
	}
	inside := req(session, "approve", "rules")
	inside.Subject = Subject{Session: "revue", InSubtree: true}
	if ok, why := Decide(inside, RoleAgent); !ok {
		t.Fatalf("a session could not read its own rules: %+v", why)
	}
}

func TestOperatorAnswersApprovalsAndReadsTheRest(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"approve", "list"}, {"approve", "allow"}, {"approve", "deny"}, {"session", "list"}, {"models", "list"}} {
		if ok, why := Decide(req(p, path...), RoleOperator); !ok {
			t.Fatalf("operator refused %v: %+v", path, why)
		}
	}
	for _, path := range [][]string{{"role", "grant"}, {"role", "list"}} {
		if ok, _ := Decide(req(p, path...), RoleOperator); ok {
			t.Fatalf("operator must not run %v", path)
		}
	}
}

func TestMemberAndViewerNeverAnswerAnApproval(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, role := range []Role{RoleViewer, RoleMember} {
		for _, path := range [][]string{{"approve", "allow"}, {"approve", "deny"}, {"approve", "rule"}, {"approve", "mode"}} {
			if ok, _ := Decide(req(p, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestApproveRefusalNamesTheOperatorRole(t *testing.T) {
	ok, why := Decide(req(Principal{ID: "chat:1"}, "approve", "allow"), RoleViewer)
	if ok {
		t.Fatal("viewer must not answer an approval")
	}
	if why.Kind != RefusalNeedsRole || why.Needed != RoleOperator {
		t.Fatalf("refusal = %+v, want the operator role named", why)
	}
}

func TestDeviceVerbsAreRefusedBelowOperator(t *testing.T) {
	for _, role := range []Role{RoleViewer, RoleMember, RoleAgent} {
		for _, path := range [][]string{{"device", "pair"}, {"device", "list"}, {"device", "approve"}, {"device", "deny"}, {"device", "revoke"}} {
			if ok, _ := Decide(req(Principal{ID: "chat:1"}, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestOperatorRunsDeviceVerbsButApprovalStaysWithOwner(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"device", "pair"}, {"device", "list"}, {"device", "deny"}, {"device", "revoke"}} {
		if ok, why := Decide(req(p, path...), RoleOperator); !ok {
			t.Fatalf("operator refused %v: %+v", path, why)
		}
	}
	if ok, _ := Decide(req(p, "device", "approve"), RoleOperator); ok {
		t.Fatal("operator must not approve a device: the signature stays with the owner")
	}
	if ok, why := Decide(req(Principal{ID: LocalPrincipal}, "device", "approve"), RoleOwner); !ok {
		t.Fatalf("owner refused device approve: %+v", why)
	}
}

func TestOperatorRefusalForApproveNamesOwner(t *testing.T) {
	_, why := Decide(req(Principal{ID: "chat:1"}, "device", "approve"), RoleOperator)
	if why.Kind != RefusalNeedsRole || why.Needed != RoleOwner {
		t.Fatalf("refusal = %+v, want the owner role named", why)
	}
}

func TestAgentNeverReachesDevices(t *testing.T) {
	p := SessionPrincipal("revue")
	for _, path := range [][]string{{"device", "list"}, {"device", "pair"}, {"device", "approve"}} {
		if ok, _ := Decide(req(p, path...), RoleAgent); ok {
			t.Fatalf("agent must not run %v", path)
		}
	}
}

func TestADeviceWithoutAnAssignmentIsAViewerEvenInAnEmptyTable(t *testing.T) {
	if got := RoleOf(DevicePrincipal("0123"), nil); got != RoleViewer {
		t.Fatalf("RoleOf(device, empty table) = %q, want viewer: a verified device must never fall back to no role", got)
	}
}

func TestADeviceTakesItsGrantedRole(t *testing.T) {
	assignments := map[string]string{DevicePrefix + "0123": "operator"}
	if got := RoleOf(DevicePrincipal("0123"), assignments); got != RoleOperator {
		t.Fatalf("RoleOf(device) = %q, want operator", got)
	}
}

func TestMemberIsGrantable(t *testing.T) {
	if !Grantable("member") {
		t.Fatal("member must be grantable")
	}
	if !strings.Contains(strings.Join(GrantableRoles(), " "), "member") {
		t.Fatalf("GrantableRoles = %v, want member listed", GrantableRoles())
	}
}

func TestReservedNamesAreNeverClaimedByAGateway(t *testing.T) {
	for _, id := range []string{LocalPrincipal, SessionPrefix + "revue", DevicePrefix + "0123"} {
		if !Reserved(id) {
			t.Fatalf("%q must be reserved", id)
		}
	}
	if Reserved("chat:1") {
		t.Fatal("a gateway account must not be reserved")
	}
}

func TestSessionEndIsRefusedToAgentAndFollowsSessionClose(t *testing.T) {
	path := []string{"session", "end"}
	ownSession := req(SessionPrincipal("revue"), path...)
	ownSession.Subject = Subject{Session: "revue", InSubtree: true}
	if ok, _ := Decide(ownSession, RoleAgent); ok {
		t.Fatal("agent must not end its own session, even though it may close it")
	}
	if ok, why := Decide(req(Principal{ID: "chat:1"}, path...), RoleOperator); !ok {
		t.Fatalf("operator refused session end: %+v", why)
	}
	namedEnd := req(SessionPrincipal("revue"), path...)
	namedEnd.Subject = Subject{Session: "revue-worker", InSubtree: true}
	if ok, why := Decide(namedEnd, RoleSteward); !ok {
		t.Fatalf("steward refused session end on its subtree: %+v", why)
	}
	closePath := []string{"session", "close"}
	for _, c := range []struct {
		name      string
		principal Principal
		role      Role
	}{
		{"steward", SessionPrincipal("revue"), RoleSteward},
		{"operator", Principal{ID: "chat:1"}, RoleOperator},
	} {
		named := func(path []string) Request {
			request := req(c.principal, path...)
			request.Subject = Subject{Session: "revue", InSubtree: true}
			return request
		}
		closeOK, _ := Decide(named(closePath), c.role)
		endOK, _ := Decide(named(path), c.role)
		if endOK != closeOK {
			t.Fatalf("%s: session end allowed=%v, session close allowed=%v", c.name, endOK, closeOK)
		}
	}
}

func TestAConnectorVerbIsGatedByItsClassAlone(t *testing.T) {
	session := SessionPrincipal("s1")
	human := Principal{ID: "chat:42"}
	cases := []struct {
		role      Role
		principal Principal
		class     ConnectorClass
		runs      bool
		escalable bool
	}{
		{RoleAgent, session, ConnectorRead, true, false},
		{RoleAgent, session, ConnectorAsk, false, true},
		{RoleAgent, session, ConnectorOperatorOnly, false, false},
		{RoleSteward, session, ConnectorRead, true, false},
		{RoleSteward, session, ConnectorAsk, false, true},
		{RoleSteward, session, ConnectorOperatorOnly, false, false},
		{RoleAgent, session, ConnectorPropose, true, false},
		{RoleSteward, session, ConnectorPropose, true, false},
		{RoleAgent, session, ConnectorSend, true, false},
		{RoleSteward, session, ConnectorSend, true, false},
		{RoleViewer, human, ConnectorSend, false, false},
		{RoleMember, human, ConnectorSend, false, false},
		{RoleOperator, human, ConnectorSend, true, false},
		{RoleViewer, human, ConnectorRead, true, false},
		{RoleViewer, human, ConnectorAsk, false, false},
		{RoleViewer, human, ConnectorPropose, false, false},
		{RoleViewer, human, ConnectorOperatorOnly, false, false},
		{RoleMember, human, ConnectorAsk, false, false},
		{RoleMember, human, ConnectorPropose, false, false},
		{RoleMember, human, ConnectorOperatorOnly, false, false},
		{RoleOperator, human, ConnectorAsk, true, false},
		{RoleOperator, human, ConnectorOperatorOnly, true, false},
		{RoleOwner, human, ConnectorOperatorOnly, true, false},
	}
	for _, tc := range cases {
		req := Request{Principal: tc.principal, Path: []string{"agenda", "invite"}, Connector: tc.class}
		if runs, _ := Decide(req, tc.role); runs != tc.runs {
			t.Errorf("%s on a %d verb runs %v, want %v", tc.role, tc.class, runs, tc.runs)
		}
		if escalable := Escalable(req, tc.role); escalable != tc.escalable {
			t.Errorf("%s on a %d verb is escalable %v, want %v", tc.role, tc.class, escalable, tc.escalable)
		}
	}
}

func TestAConnectorVerbNeverRunsAsAContributedOne(t *testing.T) {
	req := Request{Principal: SessionPrincipal("s1"), Path: []string{"drive", "write"}, Contributed: true, Connector: ConnectorAsk}
	if runs, _ := Decide(req, RoleAgent); runs {
		t.Fatal("a connector write ran for the agent role because its family looked contributed")
	}
	_, why := Decide(Request{Principal: SessionPrincipal("s1"), Path: []string{"drive", "grant"}, Connector: ConnectorOperatorOnly}, RoleSteward)
	if why.Kind != RefusalNeverForSession {
		t.Fatalf("refusal = %+v, want the operator-only reason", why)
	}
}

func TestOnlyOwnerAndOperatorAddOrLinkAPerson(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"person", "add"}, {"person", "link"}, {"person", "list"}} {
		for _, role := range []Role{RoleOwner, RoleOperator} {
			if ok, why := Decide(req(human, path...), role); !ok {
				t.Fatalf("%+v refused %v: %+v", role, path, why)
			}
		}
		for _, role := range []Role{RoleViewer, RoleMember} {
			if ok, _ := Decide(req(human, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestOnlyOwnerAndOperatorRunConnectionVerbs(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"connection", "list"}, {"connection", "add"}, {"connection", "remove"}, {"connection", "default"}, {"connection", "share"}, {"connection", "unshare"}, {"connection", "move"}} {
		for _, role := range []Role{RoleOwner, RoleOperator} {
			if ok, why := Decide(req(human, path...), role); !ok {
				t.Fatalf("%+v refused %v: %+v", role, path, why)
			}
		}
	}
	for _, path := range [][]string{{"connection", "list"}, {"connection", "add"}, {"connection", "remove"}} {
		for _, role := range []Role{RoleAgent, RoleSteward, RoleMember, RoleViewer} {
			if ok, _ := Decide(req(human, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestAMemberRunsTheConnectionVerbsAnOrgAdminNeeds(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"connection", "move"}, {"connection", "share"}, {"connection", "unshare"}, {"connection", "default"}} {
		if ok, why := Decide(req(human, path...), RoleMember); !ok {
			t.Fatalf("member refused %v: %+v: the host guard decides who administers the connection", path, why)
		}
		for _, role := range []Role{RoleAgent, RoleSteward, RoleViewer} {
			if ok, _ := Decide(req(human, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestOnlyTheOwnerRunsVaultVerbs(t *testing.T) {
	paths := [][]string{{"vault"}, {"vault", "list"}, {"vault", "set", "x"}, {"vault", "rotate"}, {"vault", "rm", "x"}, {"vault", "export"}}
	p := Principal{ID: "chat:1"}
	for _, role := range []Role{RoleOperator, RoleSteward, RoleMember, RoleViewer, RoleAgent} {
		for _, path := range paths {
			for _, contributed := range []bool{false, true} {
				r := req(p, path...)
				r.Contributed = contributed
				if ok, _ := Decide(r, role); ok {
					t.Fatalf("%s must not run %v (contributed %v)", role, path, contributed)
				}
			}
		}
	}
	for _, path := range paths {
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, path...), RoleOwner); !ok {
			t.Fatalf("owner refused %v: %+v", path, why)
		}
	}
}

func TestMCPRegistryWritesAreOwnerOnly(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, verb := range []string{"add", "remove", "restart", "import", "enable", "disable", "rule"} {
		for _, role := range []Role{RoleOperator, RoleAgent, RoleSteward} {
			if ok, _ := Decide(req(p, "mcp", verb), role); ok {
				t.Fatalf("role %v must not run mcp %s: the registry belongs to the owner", role, verb)
			}
		}
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, "mcp", verb), RoleOwner); !ok {
			t.Fatalf("owner must run mcp %+v: %+v", verb, why)
		}
	}
	if ok, why := Decide(req(p, "mcp", "list"), RoleOperator); !ok {
		t.Fatalf("operator must still read the registry: %+v", why)
	}
}

func TestASessionNeverPutsAVaultVerbToTheOperator(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, path := range [][]string{{"vault", "list"}, {"vault", "set", "x"}, {"vault", "rotate"}, {"vault", "rm", "x"}, {"vault", "export"}} {
			if Escalable(req(session, path...), role) {
				t.Fatalf("a %s session may put %v to the operator", role, path)
			}
		}
	}
}

func TestAnAgentNeverAddsAPerson(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, path := range [][]string{{"person", "add"}, {"person", "link"}} {
			if ok, _ := Decide(req(session, path...), role); ok {
				t.Fatalf("a %s session ran %v", role, path)
			}
			if Escalable(req(session, path...), role) {
				t.Fatalf("a %s session may put %v to the operator", role, path)
			}
		}
	}
}

func TestAnIdentityLinkedToAlexCannotActForSam(t *testing.T) {
	request := Request{
		Principal: Principal{ID: "chat:1"},
		Path:      []string{"session", "send"},
		Subject:   Subject{Session: "revue", Person: "sam"},
		Person:    "alex",
	}
	if ok, why := Decide(request, RoleOperator); ok {
		t.Fatal("an identity of alex acted on a session of sam")
	} else if why.Kind != RefusalOtherPerson || why.Owner != "sam" || why.Person != "alex" {
		t.Fatalf("refusal = %+v, want both people named", why)
	}
	request.Person = "sam"
	if ok, why := Decide(request, RoleOperator); !ok {
		t.Fatalf("an identity of sam was refused its own session: %+v", why)
	}
	request.Person = ""
	if ok, why := Decide(request, RoleOwner); !ok {
		t.Fatalf("the local operator, acting for everyone, was refused: %+v", why)
	}
}

func TestOnlyOwnerAndOperatorRunAnOAuthSignIn(t *testing.T) {
	cases := []struct {
		role      Role
		principal Principal
		runs      bool
	}{
		{RoleOwner, Principal{ID: LocalPrincipal}, true},
		{RoleOperator, Principal{ID: "chat:1"}, true},
		{RoleSteward, SessionPrincipal("s1"), false},
		{RoleMember, Principal{ID: "device:1"}, false},
		{RoleViewer, Principal{ID: "device:2"}, false},
		{RoleAgent, SessionPrincipal("s1"), false},
	}
	for _, tc := range cases {
		req := Request{Principal: tc.principal, Path: []string{"oauthdrive", "add"}, Connector: ConnectorAsk}
		if runs, why := Decide(req, tc.role); runs != tc.runs {
			t.Errorf("%+v runs an oauth sign in = %v, want %v: %+v", tc.role, runs, tc.runs, why)
		}
	}
}

func TestUndeclaredPluginVerbRunsOnlyForTheOwner(t *testing.T) {
	r := Request{Principal: Principal{ID: "chat:1"}, Path: []string{"drive", "read"}, Contributed: true}
	if ok, why := Decide(r, RoleOwner); !ok {
		t.Fatalf("owner refused an undeclared plugin verb: %+v", why)
	}
	for _, role := range []Role{RoleOperator, RoleMember, RoleViewer} {
		if ok, _ := Decide(r, role); ok {
			t.Fatalf("%s ran an undeclared plugin verb", role)
		}
	}
}

func TestSessionsDoNotRunAnUndeclaredPluginVerbNorAskForIt(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "read"}, Contributed: true}
	for _, role := range []Role{RoleAgent, RoleSteward} {
		if ok, _ := Decide(r, role); ok {
			t.Fatalf("%s ran an undeclared plugin verb: the plugins pass of the role does not cover it", role)
		}
		if Escalable(r, role) {
			t.Fatalf("%s may put an undeclared plugin verb to the operator", role)
		}
	}
}

func TestDeclaredPluginVerbKeepsTheRoleRule(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"channel", "read"}, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelRead}}
	if ok, why := Decide(r, RoleAgent); !ok {
		t.Fatalf("agent refused a declared plugin verb: %+v", why)
	}
	r.Principal = Principal{ID: "chat:1"}
	if ok, _ := Decide(r, RoleViewer); ok {
		t.Fatal("viewer ran a declared contributed verb")
	}
}

func TestUndeclaredConnectorVerbIsNotPutToTheOperator(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "write"}, Contributed: true, Connector: ConnectorAsk}
	for _, role := range []Role{RoleAgent, RoleSteward} {
		if Escalable(r, role) {
			t.Fatalf("%s may put an undeclared connector verb to the operator", role)
		}
	}
}

func TestUndeclaredConcernsContributedVerbsOnly(t *testing.T) {
	if Undeclared(Request{Path: []string{"session", "send"}}, RoleMember) {
		t.Fatal("an internal verb is not undeclared: its rules stand")
	}
	if Undeclared(Request{Contributed: true}, RoleNone) {
		t.Fatal("role none decides nothing, so nothing is undeclared")
	}
}

func TestSessionReadVerbsByRole(t *testing.T) {
	principal := Principal{ID: "chat:1"}
	tests := []struct {
		path                  []string
		viewer, member, agent bool
	}{
		{[]string{"session", "pr", "show"}, true, true, false},
		{[]string{"worktree", "list"}, true, true, false},
		{[]string{"worktree", "branches"}, true, true, false},
		{[]string{"session", "changes"}, false, true, false},
		{[]string{"session", "commits"}, false, true, false},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.path, " "), func(t *testing.T) {
			r := req(principal, tt.path...)
			if ok, why := Decide(r, RoleViewer); ok != tt.viewer {
				t.Fatalf("viewer = %v, want %v: %+v", ok, tt.viewer, why)
			}
			if ok, why := Decide(r, RoleMember); ok != tt.member {
				t.Fatalf("member = %v, want %v: %+v", ok, tt.member, why)
			}
			if ok, why := Decide(r, RoleAgent); ok != tt.agent {
				t.Fatalf("agent = %v, want %v: %+v", ok, tt.agent, why)
			}
		})
	}
}

func TestAPluginVerbDeclaredAdminIsRefusedToSessionsWhateverItsName(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"fakeplug", "wipe"}, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelAdmin}}
	for _, role := range []Role{RoleAgent, RoleSteward} {
		if ok, why := Decide(r, role); ok {
			t.Fatalf("%s ran a plugin verb declared admin: %+v", role, why)
		}
		if Escalable(r, role) {
			t.Fatalf("%s may put a plugin verb declared admin to the operator", role)
		}
	}
	if ok, why := Decide(r, RoleOperator); !ok {
		t.Fatalf("operator refused a plugin verb declared admin: %+v", why)
	}
}

func declaredAt(resource contracts.Resource, level contracts.Level) *contracts.Access {
	return &contracts.Access{Resource: resource, Level: level}
}

func decideDeclared(role Role, path []string, access *contracts.Access) (bool, Refusal) {
	return Decide(Request{Principal: Principal{ID: "chat:1"}, Path: path, Access: access}, role)
}

func TestAnAdministerDeclarationRunsForOwnerOperatorAndSteward(t *testing.T) {
	for _, role := range []Role{RoleOwner, RoleOperator, RoleSteward} {
		if ok, why := decideDeclared(role, []string{"session", "info"}, declaredAt("session", contracts.LevelAdmin)); !ok {
			t.Fatalf("%s refused a verb declared administer: %+v", role, why)
		}
	}
}

func TestEachRoleReachesExactlyItsLevels(t *testing.T) {
	allLevels := []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin}
	reach := []struct {
		role    Role
		reached []contracts.Level
	}{
		{RoleOwner, allLevels},
		{RoleOperator, allLevels},
		{RoleSteward, allLevels},
		{RoleMember, []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend}},
		{RoleAgent, []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend}},
		{RoleViewer, []contracts.Level{contracts.LevelRead}},
	}
	for _, entry := range reach {
		for _, level := range allLevels {
			ok, why := decideDeclared(entry.role, []string{"session", "info"}, declaredAt("session", level))
			want := slices.Contains(entry.reached, level)
			if ok != want {
				t.Fatalf("%s at %s: ok=%v, want %v (%+v)", entry.role, level, ok, want, why)
			}
			if !want && why.Kind != RefusalNoLevel {
				t.Fatalf("%s at %s refused for %v, want RefusalNoLevel", entry.role, level, why.Kind)
			}
		}
	}
}

func TestAnUndeclaredLevelIsRefusedToEveryRole(t *testing.T) {
	for _, role := range []Role{RoleOwner, RoleOperator, RoleSteward, RoleMember, RoleAgent, RoleViewer} {
		if ok, why := decideDeclared(role, []string{"session", "info"}, declaredAt("session", contracts.Level(0))); ok || why.Kind != RefusalNoLevel {
			t.Fatalf("%s ran a verb declared at an unknown level: ok=%v %+v", role, ok, why)
		}
	}
}

func TestALevelAloneGrantsNothing(t *testing.T) {
	ok, why := decideDeclared(RoleViewer, []string{"session", "send"}, declaredAt("session", contracts.LevelRead))
	want := Refusal{Kind: RefusalNeedsRole, Verb: "session send", Principal: "chat:1", Held: RoleViewer, Needed: RoleMember}
	if ok || why != want {
		t.Fatalf("a viewer sent into a session on a read level: ok=%v %+v, want %+v", ok, why, want)
	}
}

func TestAContributedVerbIsNotJudgedByTheLevelTable(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"channel", "post"}, Contributed: true, Access: declaredAt(contracts.ResourceConnection, contracts.LevelWrite)}
	if ok, why := Decide(r, RoleAgent); !ok {
		t.Fatalf("agent refused a contributed verb declared write: %+v", why)
	}
}

func TestAConnectorVerbIsNotJudgedByTheLevelTable(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "read"}, Connector: ConnectorRead, Access: declaredAt(contracts.ResourceConnection, contracts.LevelWrite)}
	if ok, why := Decide(r, RoleAgent); !ok {
		t.Fatalf("agent refused a connector verb declared write: %+v", why)
	}
}

func TestTheLevelCheckOfSessionCreateReachesMemberAndAgentAtWriteAndRefusesAdminister(t *testing.T) {
	request := func(level contracts.Level) Request {
		return Request{Path: []string{"session", "create"}, Access: declaredAt("session", level)}
	}
	for _, role := range []Role{RoleMember, RoleAgent} {
		if levelRefused(request(contracts.LevelWrite), role) {
			t.Fatalf("%s refused at the declared level écrire of session create", role)
		}
		if !levelRefused(request(contracts.LevelAdmin), role) {
			t.Fatalf("%s reaches administer on session create", role)
		}
	}
}

func TestTheCatalogIsReadByEveryRoleThatReadsTheContributions(t *testing.T) {
	human := Principal{ID: "chat:1"}
	session := SessionPrincipal("revue")
	cases := []struct {
		principal Principal
		role      Role
	}{
		{human, RoleViewer},
		{human, RoleMember},
		{human, RoleOperator},
		{human, RoleOwner},
		{session, RoleAgent},
		{session, RoleSteward},
	}
	for _, tc := range cases {
		contributions, _ := Decide(req(tc.principal, "ui", "contributions"), tc.role)
		catalog, _ := Decide(req(tc.principal, "ui", "catalog"), tc.role)
		if !contributions || catalog != contributions {
			t.Errorf("%s ui catalog = %v, ui contributions = %v", tc.role, catalog, contributions)
		}
	}
}

func TestUIAppsVerbsAreGrantedToPeopleOnly(t *testing.T) {
	human := Principal{ID: "chat:1"}
	session := SessionPrincipal("revue")
	cases := []struct {
		principal Principal
		role      Role
		reads     bool
		writes    bool
	}{
		{human, RoleViewer, true, false},
		{human, RoleMember, true, true},
		{human, RoleOperator, true, true},
		{human, RoleOwner, true, true},
		{session, RoleAgent, false, false},
		{session, RoleSteward, false, false},
	}
	for _, tc := range cases {
		for _, verb := range []string{"list", "get"} {
			if ok, _ := Decide(req(tc.principal, "ui", "apps", verb), tc.role); ok != tc.reads {
				t.Errorf("%s ui apps %s = %v, want %v", tc.role, verb, ok, tc.reads)
			}
		}
		for _, verb := range []string{"set", "delete"} {
			request := req(tc.principal, "ui", "apps", verb)
			if ok, _ := Decide(request, tc.role); ok != tc.writes {
				t.Errorf("%s ui apps %s = %v, want %v", tc.role, verb, ok, tc.writes)
			}
			if Escalable(request, tc.role) {
				t.Errorf("%s may ask for ui apps %s", tc.role, verb)
			}
		}
	}
}

func TestTheInterfaceProfileBelongsToTheHumanAlone(t *testing.T) {
	human := Principal{ID: "chat:1"}
	session := SessionPrincipal("revue")
	cases := []struct {
		principal Principal
		role      Role
		reads     bool
		writes    bool
	}{
		{human, RoleViewer, true, false},
		{human, RoleMember, true, true},
		{human, RoleOperator, true, true},
		{human, RoleOwner, true, true},
		{session, RoleAgent, false, false},
		{session, RoleSteward, false, false},
	}
	for _, tc := range cases {
		if ok, _ := Decide(req(tc.principal, "ui", "contributions"), tc.role); !ok {
			t.Errorf("%s refused ui contributions", tc.role)
		}
		if ok, _ := Decide(req(tc.principal, "ui", "prefs", "get"), tc.role); ok != tc.reads {
			t.Errorf("%s ui prefs get = %v, want %v", tc.role, ok, tc.reads)
		}
		for _, verb := range []string{"set", "reset"} {
			request := req(tc.principal, "ui", "prefs", verb)
			if ok, _ := Decide(request, tc.role); ok != tc.writes {
				t.Errorf("%s ui prefs %s = %v, want %v", tc.role, verb, ok, tc.writes)
			}
			if Escalable(request, tc.role) {
				t.Errorf("%s may ask for ui prefs %s", tc.role, verb)
			}
		}
	}
}

func TestOnlyTheOwnerWritesAPluginSetting(t *testing.T) {
	human := Principal{ID: "chat:1"}
	session := SessionPrincipal("revue")
	cases := []struct {
		principal Principal
		role      Role
		reads     bool
		writes    bool
	}{
		{human, RoleViewer, false, false},
		{human, RoleMember, true, false},
		{human, RoleOperator, true, false},
		{human, RoleOwner, true, true},
		{session, RoleAgent, false, false},
		{session, RoleSteward, false, false},
	}
	for _, tc := range cases {
		if ok, _ := Decide(req(tc.principal, "settings", "describe"), tc.role); !ok {
			t.Errorf("%s refused settings describe", tc.role)
		}
		if ok, _ := Decide(req(tc.principal, "settings", "get"), tc.role); ok != tc.reads {
			t.Errorf("%s settings get = %v, want %v", tc.role, ok, tc.reads)
		}
		if ok, _ := Decide(req(tc.principal, "settings", "set"), tc.role); ok != tc.writes {
			t.Errorf("%s settings set = %v, want %v", tc.role, ok, tc.writes)
		}
	}
}

func TestNoSessionSetsOrReadsAPluginSettingEvenByApproval(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Role{RoleAgent, RoleSteward} {
		for _, verb := range []string{"get", "set"} {
			request := req(session, "settings", verb)
			if Escalable(request, role) {
				t.Errorf("%s may ask the operator for settings %s", role, verb)
			}
		}
	}
}

func TestNoSessionSetsAPluginSettingEvenBySteward(t *testing.T) {
	session := SessionPrincipal("revue")
	if ok, _ := Decide(req(session, "settings", "set"), RoleSteward); ok {
		t.Error("steward runs settings set")
	}
}

func TestVerdictVerbsAreRefusedToASessionOnItsOwnSession(t *testing.T) {
	own := Request{Principal: SessionPrincipal("revue"), Subject: Subject{Session: "revue", InSubtree: true}}
	operatorOnly := [][]string{
		{"session", "pr", "approve"},
		{"session", "pr", "request-changes"},
		{"session", "pr", "merge"},
	}
	for _, path := range operatorOnly {
		request := own
		request.Path = path
		ok, why := Decide(request, RoleAgent)
		if ok {
			t.Fatalf("an agent was admitted to %v on its own session: approve, request-changes and merge belong to the operator", path)
		}
		if why.Kind != RefusalSessionAlone {
			t.Fatalf("refusal of %v = %+v, want the session reason RefusalSessionAlone", path, why)
		}
		if ok, why := Decide(Request{Path: path}, RoleOwner); !ok {
			t.Fatalf("the operator socket was refused %v: %+v", path, why)
		}
	}
}

func TestApproveGrantedIsARead(t *testing.T) {
	if Writes([]string{"approve", "granted"}, false, false) {
		t.Fatal("approve granted only reads the count of the day, it must not be a write")
	}
}

func TestOwnerFollowsAnotherPeoplesSessionOperatorIsRefused(t *testing.T) {
	follow := Request{Principal: Principal{ID: "chat:1"}, Path: []string{"session", "follow"}, Subject: Subject{Session: "revue", Person: "sam"}, Person: "alex"}
	if ok, why := Decide(follow, RoleOwner); !ok {
		t.Fatalf("owner refused to follow the session of sam: %+v", why)
	}
	if ok, why := Decide(follow, RoleOperator); ok || why.Kind != RefusalOtherPerson {
		t.Fatalf("operator followed the session of sam: ok=%v %+v, want refused as another person's session", ok, why)
	}
	send := Request{Principal: Principal{ID: "chat:1"}, Path: []string{"session", "send"}, Subject: Subject{Session: "revue", Person: "sam"}, Person: "alex"}
	for _, role := range []Role{RoleOwner, RoleOperator} {
		if ok, why := Decide(send, role); ok || why.Kind != RefusalOtherPerson {
			t.Fatalf("%s sent to the session of sam: ok=%v %+v", role, ok, why)
		}
	}
}

func TestRoleNoneRefusesAnUnnamedCallOnADeclaredVerb(t *testing.T) {
	request := req(Principal{}, "session", "close")
	request.Access = &contracts.Access{Level: contracts.LevelAdmin}
	ok, why := Decide(request, RoleNone)
	if ok || why.Kind != RefusalNoPrincipal {
		t.Fatalf("a call naming no identity ran a declared verb: ok=%v why=%+v", ok, why)
	}
}

func TestRoleNoneStillAllowsALinkedCallerOnADeclaredVerb(t *testing.T) {
	request := req(Principal{ID: "chat:1"}, "session", "close")
	request.Access = &contracts.Access{Level: contracts.LevelAdmin}
	if ok, why := Decide(request, RoleNone); !ok {
		t.Fatalf("a linked caller with no role table was refused: %+v", why)
	}
}

func TestRoleNoneRefusesAnUnnamedMutationEvenWithoutADeclaration(t *testing.T) {
	ok, why := Decide(req(Principal{}, "host", "rm"), RoleNone)
	if ok || why.Kind != RefusalNoPrincipal {
		t.Fatalf("a call naming no identity ran a mutating verb it did not declare: ok=%v why=%+v", ok, why)
	}
}

func TestRoleNoneAllowsAnUnnamedReadOnlyCall(t *testing.T) {
	request := req(Principal{}, "session", "list")
	request.Access = &contracts.Access{Level: contracts.LevelRead}
	request.ReadOnly = true
	if ok, why := Decide(request, RoleNone); !ok {
		t.Fatalf("a call naming no identity was refused on a read-only verb: %+v", why)
	}
}
