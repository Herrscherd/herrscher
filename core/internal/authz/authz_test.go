package authz

import (
	"errors"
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
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, path...), Human(RoleOwner)); !ok {
			t.Fatalf("owner refused %v: %+v", path, why)
		}
	}
}

func TestEveryPairedViewerReadsTheServedRoutes(t *testing.T) {
	p := Principal{ID: "device:1"}
	if ok, why := Decide(req(p, "routes"), Human(RoleViewer)); !ok {
		t.Fatalf("viewer must run routes: %+v", why)
	}
}

func TestOperatorRunsEverythingButRole(t *testing.T) {
	p := Principal{ID: "chat:1"}
	if ok, _ := Decide(req(p, "approve", "rule"), Human(RoleOperator)); !ok {
		t.Fatal("operator must run approve rule")
	}
	ok, why := Decide(req(p, "role", "grant"), Human(RoleOperator))
	if ok {
		t.Fatal("operator must not run role grant: it could elevate itself")
	}
	if why.Kind == RefusalNone {
		t.Fatal("a refusal must say something")
	}
}

func TestViewerReadsAndNothingElse(t *testing.T) {
	p := Principal{ID: "chat:1"}
	if ok, why := Decide(req(p, "session", "list"), Human(RoleViewer)); !ok {
		t.Fatalf("viewer must run session list: %+v", why)
	}
	if ok, _ := Decide(req(p, "session", "send"), Human(RoleViewer)); ok {
		t.Fatal("viewer must not run session send")
	}
	if ok, _ := Decide(req(p, "approve", "allow"), Human(RoleViewer)); ok {
		t.Fatal("viewer must not answer an approval")
	}
	if ok, _ := Decide(req(p, "session", "set-title"), Human(RoleViewer)); ok {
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
		if ok, _ := Decide(req(human, tc.path...), Human(RoleViewer)); ok != tc.viewer {
			t.Errorf("viewer %v = %v, want %v", tc.path, ok, tc.viewer)
		}
		if ok, _ := Decide(req(human, tc.path...), Human(RoleMember)); ok != tc.member {
			t.Errorf("member %v = %v, want %v", tc.path, ok, tc.member)
		}
		if ok, _ := Decide(req(human, tc.path...), Human(RoleOwner)); !ok {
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
		if ok, _ := Decide(req(human, tc.path...), Human(RoleViewer)); ok != tc.viewer {
			t.Errorf("viewer %v = %v, want %v", tc.path, ok, tc.viewer)
		}
		if ok, _ := Decide(req(human, tc.path...), Human(RoleMember)); ok != tc.member {
			t.Errorf("member %v = %v, want %v", tc.path, ok, tc.member)
		}
		if ok, _ := Decide(req(human, tc.path...), Human(RoleOwner)); !ok {
			t.Errorf("owner refused %v", tc.path)
		}
	}
}

func TestNoSessionReachesAProjectVerb(t *testing.T) {
	session := SessionPrincipal("s1")
	for _, path := range [][]string{{"project", "list"}, {"project", "show"}, {"project", "add"}, {"project", "role"}, {"project", "host-add"}, {"project", "visibility"}, {"project", "element"}} {
		for _, role := range []Holder{Agent(), Steward()} {
			if ok, _ := Decide(req(session, path...), role); ok {
				t.Errorf("session as %v reached %v", role, path)
			}
		}
	}
}

func TestUnknownVerbIsRefusedForAllowListRoles(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, role := range []Holder{Human(RoleViewer), Agent()} {
		if ok, _ := Decide(req(p, "quantum", "entangle"), role); ok {
			t.Fatalf("%s must refuse a verb no list names", role)
		}
	}
	if ok, _ := Decide(req(p, "quantum", "entangle"), Human(RoleOwner)); !ok {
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
		if ok, why := Decide(req(p, path...), Agent()); !ok {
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
		if ok, _ := Decide(req(p, path...), Agent()); ok {
			t.Fatalf("agent must not run %v", path)
		}
	}
}

func TestAnAgentCannotOpenASessionThatEscapesItsOwnPolicy(t *testing.T) {
	ok, why := Decide(req(SessionPrincipal("revue"), "session", "create"), Agent())
	if ok {
		t.Fatal("a session that can create a session can create one with no policy")
	}
	if why.Kind != RefusalSessionCreate {
		t.Fatalf("refusal must name the way that stays open: %+v", why)
	}
}

func TestAnApproveVerbNobodyNamedIsStillRefusedToAnAgent(t *testing.T) {
	p := SessionPrincipal("revue")
	if ok, why := Decide(req(p, "approve", "ask"), Agent()); !ok {
		t.Fatalf("agent must reach approve ask, which is how its own hook works: %+v", why)
	}
	if ok, _ := Decide(req(p, "approve", "escalate"), Agent()); ok {
		t.Fatal("an approve verb no list names must be refused")
	}
}

func TestAgentRefusalTellsTheModelWhatToDo(t *testing.T) {
	_, why := Decide(req(SessionPrincipal("revue"), "approve", "rule"), Agent())
	if why.Kind != RefusalSessionAlone && why.Kind != RefusalNeverForSession {
		t.Fatalf("a session refused approve rule gets a session reason, got %+v", why)
	}
	if why.Verb != "approve rule" {
		t.Fatalf("refusal names %q, want approve rule", why.Verb)
	}
}

func TestHumanRefusalNamesTheRoleThatWouldRunIt(t *testing.T) {
	_, why := Decide(req(Principal{ID: "chat:5678"}, "approve", "rule"), Human(RoleViewer))
	want := Refusal{Kind: RefusalNeedsRole, Verb: "approve rule", Principal: "chat:5678", Held: Human(RoleViewer), Needed: RoleOperator}
	if why != want {
		t.Fatalf("refusal = %+v, want %+v", why, want)
	}
}

func TestPluginVerbsAreAllowedToAnAgentAndNotToAViewer(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"channel", "post"}, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelSend}}
	if ok, why := Decide(r, Agent()); !ok {
		t.Fatalf("agent must reach the verbs its capabilities block promises: %+v", why)
	}
	r.Principal = Principal{ID: "chat:1"}
	if ok, _ := Decide(r, Human(RoleViewer)); ok {
		t.Fatal("viewer must not run a contributed verb")
	}
}

func TestScopeBindsSessionsToTheirOwnSubtree(t *testing.T) {
	p := SessionPrincipal("revue")
	own := Request{Principal: p, Path: []string{"session", "send"}, Subject: Subject{Session: "revue", InSubtree: true}}
	if ok, why := Decide(own, Agent()); !ok {
		t.Fatalf("a session must reach itself: %+v", why)
	}
	child := Request{Principal: p, Path: []string{"session", "send"}, Subject: Subject{Session: "revue-worker", InSubtree: true}}
	if ok, why := Decide(child, Agent()); !ok {
		t.Fatalf("a session must reach a session it delegated: %+v", why)
	}
	cousin := Request{Principal: p, Path: []string{"session", "send"}, Subject: Subject{Session: "release", InSubtree: false}}
	ok, why := Decide(cousin, Agent())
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
	if ok, why := Decide(r, Human(RoleOperator)); !ok {
		t.Fatalf("an operator must reach any session: %+v", why)
	}
}

func TestRoleNoneDecidesNothing(t *testing.T) {
	if ok, _ := Decide(req(Principal{ID: "chat:1"}, "host", "rm"), Human(RoleNone)); !ok {
		t.Fatal("no role means the daemon does not decide, which is not the same as refusing")
	}
}

func holderFor(t *testing.T, principal Principal, raw map[string]string) Holder {
	t.Helper()
	assignments, err := ParseAssignments(raw)
	if err != nil {
		t.Fatalf("ParseAssignments(%v): %v", raw, err)
	}
	return HolderOf(principal, assignments)
}

func TestHolderOfLocalIsAlwaysOwner(t *testing.T) {
	if got := holderFor(t, Principal{ID: LocalPrincipal}, map[string]string{LocalPrincipal: "viewer"}); got != Human(RoleOwner) {
		t.Fatalf("HolderOf(local) = %v, want owner: opening that socket already needs the daemon's uid", got)
	}
}

func TestASessionIsAgentUnlessGrantedSteward(t *testing.T) {
	if got := holderFor(t, SessionPrincipal("revue"), map[string]string{"session:revue": "steward"}); got != Steward() {
		t.Errorf("HolderOf(session granted steward) = %v, want steward", got)
	}
	if got := holderFor(t, SessionPrincipal("revue"), nil); got != Agent() {
		t.Errorf("HolderOf(session ungranted) = %v, want agent", got)
	}
}

func TestAStewardSessionLeavesHumansWithoutARole(t *testing.T) {
	assignments := map[string]string{"session:revue": "steward"}
	if got := holderFor(t, Principal{ID: "chat:1"}, assignments); got != Human(RoleNone) {
		t.Fatalf("HolderOf(human) = %v, want none: trusting a session must not demote every human to viewer", got)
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
	verdict := func(role Holder, path []string) int {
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
		if got := verdict(Agent(), tc.path); got != tc.agent {
			t.Errorf("agent %v = %d, want %d (0 runs, 1 asks, 2 never)", tc.path, got, tc.agent)
		}
		if got := verdict(Steward(), tc.path); got != tc.steward {
			t.Errorf("steward %v = %d, want %d (0 runs, 1 asks, 2 never)", tc.path, got, tc.steward)
		}
	}
}

func TestANeverVerbSaysEvenApprovalWillNotRunIt(t *testing.T) {
	_, why := Decide(req(SessionPrincipal("revue"), "role", "grant"), Agent())
	if why.Kind != RefusalNeverForSession {
		t.Fatalf("refusal = %+v, want a verb no approval runs", why)
	}
	_, why = Decide(req(SessionPrincipal("revue"), "agent", "create"), Agent())
	if why.Kind != RefusalSessionAlone {
		t.Fatalf("refusal = %+v, want the session reason that names the steward role", why)
	}
}

func TestARefusedVerbIsPutToTheOperatorOnlyWhenNothingElseForbidsIt(t *testing.T) {
	session := SessionPrincipal("revue")
	cases := []struct {
		name string
		req  Request
		role Holder
		want bool
	}{
		{"a configuration verb", req(session, "schedule", "add"), Agent(), true},
		{"a verb no list names", req(session, "agent", "create"), Agent(), true},
		{"a verb the agent already runs", req(session, "session", "list"), Agent(), false},
		{"granting a role", req(session, "role", "grant"), Agent(), false},
		{"answering an approval", req(session, "approve", "allow"), Agent(), false},
		{"a lifecycle verb outside the subtree", Request{Principal: session, Path: []string{"session", "close"}, Subject: Subject{Session: "other"}}, Agent(), true},
		{"a lifecycle verb in its own subtree runs at once", Request{Principal: session, Path: []string{"session", "close"}, Subject: Subject{Session: "revue", InSubtree: true}}, Agent(), false},
		{"a verb outside the subtree that is not a lifecycle verb", Request{Principal: session, Path: []string{"session", "send"}, Subject: Subject{Session: "other"}}, Agent(), false},
		{"a human viewer", req(Principal{ID: "chat:1"}, "schedule", "add"), Human(RoleViewer), false},
	}
	for _, tc := range cases {
		if got := Escalable(tc.req, tc.role); got != tc.want {
			t.Errorf("%s: Escalable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAnEmptyTableEnforcesNothingOnHumans(t *testing.T) {
	if got := holderFor(t, Principal{ID: "chat:1"}, nil); got != Human(RoleNone) {
		t.Fatalf("HolderOf = %v, want none: an install that configured nothing must not change", got)
	}
}

func TestASessionClosesArchivesAndInterruptsItselfAndItsDelegates(t *testing.T) {
	for _, role := range []Holder{Agent(), Steward()} {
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
	for _, role := range []Holder{Agent(), Steward()} {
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
	for _, role := range []Holder{Agent(), Steward()} {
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
	for _, role := range []Holder{Agent(), Steward()} {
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
	for _, role := range []Holder{Agent(), Steward()} {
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
		if ok, _ := Decide(request, Agent()); ok {
			t.Fatalf("an agent ran %v on its own session", path)
		}
		if !Escalable(request, Agent()) {
			t.Fatalf("an agent's %v on its own session is no longer put to the operator", path)
		}
	}
}

func TestALifecycleVerbOnAnotherPersonsSessionInTheSubtreeIsRefusedWithoutEscalation(t *testing.T) {
	for _, role := range []Holder{Agent(), Steward()} {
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
	for _, role := range []Holder{Agent(), Steward()} {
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
	if ok, _ := Decide(request, Agent()); ok {
		t.Fatal("an agent ran session end on its own subtree")
	}
	if !Escalable(request, Agent()) {
		t.Fatal("an agent's session end on its own subtree is not put to the operator")
	}
}

func TestAStewardsLifecycleActsAreAnnouncedAsStewardActs(t *testing.T) {
	for _, verb := range []string{"close", "archive", "interrupt", "end"} {
		if !StewardAct(Steward(), []string{"session", verb}, false, NotConnector) {
			t.Fatalf("steward session %s is announced as a direct act", verb)
		}
	}
	if StewardAct(Steward(), []string{"session", "send"}, false, NotConnector) {
		t.Fatal("steward session send is announced as a steward act, but an agent runs it")
	}
	if StewardAct(Agent(), []string{"session", "close"}, false, NotConnector) {
		t.Fatal("agent session close is announced as a steward act")
	}
}

func TestAHumanMemberNeverRunsASessionLifecycleVerb(t *testing.T) {
	for _, verb := range []string{"close", "archive", "interrupt"} {
		if ok, _ := Decide(req(Principal{ID: "chat:1"}, "session", verb), Human(RoleMember)); ok {
			t.Fatalf("a member ran session %s", verb)
		}
	}
}

func TestTheFirstAssignmentMakesEveryoneElseAViewer(t *testing.T) {
	assignments := map[string]string{"chat:1": "owner"}
	if got := holderFor(t, Principal{ID: "chat:1"}, assignments); got != Human(RoleOwner) {
		t.Fatalf("HolderOf(named) = %v, want owner", got)
	}
	if got := holderFor(t, Principal{ID: "chat:2"}, assignments); got != Human(RoleViewer) {
		t.Fatalf("HolderOf(unnamed) = %v, want viewer", got)
	}
}

func TestAnUnknownRoleNameIsAParseError(t *testing.T) {
	if _, err := ParseAssignments(map[string]string{"chat:1": "archduke"}); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("ParseAssignments(archduke) = %v, want ErrUnknownRole: a hand-edited typo must not widen anything", err)
	}
	if _, err := ParseRole("archduke"); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("ParseRole(archduke) = %v, want ErrUnknownRole", err)
	}
}

func TestAgentIsNotGrantable(t *testing.T) {
	for _, name := range []string{"agent", "steward"} {
		if _, err := ParseAssignment("chat:1", name); err == nil {
			t.Fatalf("%s must not be grantable to a human", name)
		}
	}
	if _, err := ParseAssignment(SessionPrefix+"revue", "owner"); err == nil {
		t.Fatal("a session may be granted steward and nothing else")
	}
	if got, err := ParseAssignment(SessionPrefix+"revue", "steward"); err != nil || got != Steward() {
		t.Fatalf("ParseAssignment(session steward) = %v, %v, want steward", got, err)
	}
	for _, role := range []Role{RoleOwner, RoleOperator, RoleViewer} {
		if !Grantable(role) {
			t.Fatalf("%s must be grantable", role)
		}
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
	def, _ := definitionOf(Agent())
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
		if ok, why := Decide(req(human, path...), Human(RoleViewer)); !ok {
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
		role      Holder
		principal Principal
	}{
		{Agent(), session},
		{Steward(), session},
		{Human(RoleViewer), human},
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
	if ok, _ := Decide(outside, Agent()); ok {
		t.Fatal("a session read the rules of a session outside its subtree")
	}
	inside := req(session, "approve", "rules")
	inside.Subject = Subject{Session: "revue", InSubtree: true}
	if ok, why := Decide(inside, Agent()); !ok {
		t.Fatalf("a session could not read its own rules: %+v", why)
	}
}

func TestOperatorAnswersApprovalsAndReadsTheRest(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"approve", "list"}, {"approve", "allow"}, {"approve", "deny"}, {"session", "list"}, {"models", "list"}} {
		if ok, why := Decide(req(p, path...), Human(RoleOperator)); !ok {
			t.Fatalf("operator refused %v: %+v", path, why)
		}
	}
	for _, path := range [][]string{{"role", "grant"}, {"role", "list"}} {
		if ok, _ := Decide(req(p, path...), Human(RoleOperator)); ok {
			t.Fatalf("operator must not run %v", path)
		}
	}
}

func TestMemberAndViewerNeverAnswerAnApproval(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, role := range []Holder{Human(RoleViewer), Human(RoleMember)} {
		for _, path := range [][]string{{"approve", "allow"}, {"approve", "deny"}, {"approve", "rule"}, {"approve", "mode"}} {
			if ok, _ := Decide(req(p, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestApproveRefusalNamesTheOperatorRole(t *testing.T) {
	ok, why := Decide(req(Principal{ID: "chat:1"}, "approve", "allow"), Human(RoleViewer))
	if ok {
		t.Fatal("viewer must not answer an approval")
	}
	if why.Kind != RefusalNeedsRole || why.Needed != RoleOperator {
		t.Fatalf("refusal = %+v, want the operator role named", why)
	}
}

func TestDeviceVerbsAreRefusedBelowOperator(t *testing.T) {
	for _, role := range []Holder{Human(RoleViewer), Human(RoleMember), Agent()} {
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
		if ok, why := Decide(req(p, path...), Human(RoleOperator)); !ok {
			t.Fatalf("operator refused %v: %+v", path, why)
		}
	}
	if ok, _ := Decide(req(p, "device", "approve"), Human(RoleOperator)); ok {
		t.Fatal("operator must not approve a device: the signature stays with the owner")
	}
	if ok, why := Decide(req(Principal{ID: LocalPrincipal}, "device", "approve"), Human(RoleOwner)); !ok {
		t.Fatalf("owner refused device approve: %+v", why)
	}
}

func TestOperatorRefusalForApproveNamesOwner(t *testing.T) {
	_, why := Decide(req(Principal{ID: "chat:1"}, "device", "approve"), Human(RoleOperator))
	if why.Kind != RefusalNeedsRole || why.Needed != RoleOwner {
		t.Fatalf("refusal = %+v, want the owner role named", why)
	}
}

func TestAgentNeverReachesDevices(t *testing.T) {
	p := SessionPrincipal("revue")
	for _, path := range [][]string{{"device", "list"}, {"device", "pair"}, {"device", "approve"}} {
		if ok, _ := Decide(req(p, path...), Agent()); ok {
			t.Fatalf("agent must not run %v", path)
		}
	}
}

func TestADeviceWithoutAnAssignmentIsAViewerEvenInAnEmptyTable(t *testing.T) {
	if got := holderFor(t, DevicePrincipal("0123"), nil); got != Human(RoleViewer) {
		t.Fatalf("HolderOf(device, empty table) = %v, want viewer: a verified device must never fall back to no role", got)
	}
}

func TestADeviceTakesItsGrantedRole(t *testing.T) {
	if got := holderFor(t, DevicePrincipal("0123"), map[string]string{DevicePrefix + "0123": "operator"}); got != Human(RoleOperator) {
		t.Fatalf("HolderOf(device) = %v, want operator", got)
	}
}

func TestMemberIsGrantable(t *testing.T) {
	if !Grantable(RoleMember) {
		t.Fatal("member must be grantable")
	}
	if !slices.Contains(GrantableRoles(), RoleMember) {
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
	if ok, _ := Decide(ownSession, Agent()); ok {
		t.Fatal("agent must not end its own session, even though it may close it")
	}
	if ok, why := Decide(req(Principal{ID: "chat:1"}, path...), Human(RoleOperator)); !ok {
		t.Fatalf("operator refused session end: %+v", why)
	}
	namedEnd := req(SessionPrincipal("revue"), path...)
	namedEnd.Subject = Subject{Session: "revue-worker", InSubtree: true}
	if ok, why := Decide(namedEnd, Steward()); !ok {
		t.Fatalf("steward refused session end on its subtree: %+v", why)
	}
	closePath := []string{"session", "close"}
	for _, c := range []struct {
		name      string
		principal Principal
		role      Holder
	}{
		{"steward", SessionPrincipal("revue"), Steward()},
		{"operator", Principal{ID: "chat:1"}, Human(RoleOperator)},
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
		role      Holder
		principal Principal
		class     ConnectorClass
		runs      bool
		escalable bool
	}{
		{Agent(), session, ConnectorRead, true, false},
		{Agent(), session, ConnectorAsk, false, true},
		{Agent(), session, ConnectorOperatorOnly, false, false},
		{Steward(), session, ConnectorRead, true, false},
		{Steward(), session, ConnectorAsk, false, true},
		{Steward(), session, ConnectorOperatorOnly, false, false},
		{Agent(), session, ConnectorPropose, true, false},
		{Steward(), session, ConnectorPropose, true, false},
		{Agent(), session, ConnectorSend, true, false},
		{Steward(), session, ConnectorSend, true, false},
		{Human(RoleViewer), human, ConnectorSend, false, false},
		{Human(RoleMember), human, ConnectorSend, false, false},
		{Human(RoleOperator), human, ConnectorSend, true, false},
		{Human(RoleViewer), human, ConnectorRead, true, false},
		{Human(RoleViewer), human, ConnectorAsk, false, false},
		{Human(RoleViewer), human, ConnectorPropose, false, false},
		{Human(RoleViewer), human, ConnectorOperatorOnly, false, false},
		{Human(RoleMember), human, ConnectorAsk, false, false},
		{Human(RoleMember), human, ConnectorPropose, false, false},
		{Human(RoleMember), human, ConnectorOperatorOnly, false, false},
		{Human(RoleOperator), human, ConnectorAsk, true, false},
		{Human(RoleOperator), human, ConnectorOperatorOnly, true, false},
		{Human(RoleOwner), human, ConnectorOperatorOnly, true, false},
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
	if runs, _ := Decide(req, Agent()); runs {
		t.Fatal("a connector write ran for the agent role because its family looked contributed")
	}
	_, why := Decide(Request{Principal: SessionPrincipal("s1"), Path: []string{"drive", "grant"}, Connector: ConnectorOperatorOnly}, Steward())
	if why.Kind != RefusalNeverForSession {
		t.Fatalf("refusal = %+v, want the operator-only reason", why)
	}
}

func TestOnlyOwnerAndOperatorAddOrLinkAPerson(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"person", "add"}, {"person", "link"}, {"person", "list"}} {
		for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator)} {
			if ok, why := Decide(req(human, path...), role); !ok {
				t.Fatalf("%+v refused %v: %+v", role, path, why)
			}
		}
		for _, role := range []Holder{Human(RoleViewer), Human(RoleMember)} {
			if ok, _ := Decide(req(human, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestOnlyOwnerAndOperatorRunConnectionVerbs(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"connection", "list"}, {"connection", "add"}, {"connection", "remove"}, {"connection", "default"}, {"connection", "share"}, {"connection", "unshare"}, {"connection", "move"}} {
		for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator)} {
			if ok, why := Decide(req(human, path...), role); !ok {
				t.Fatalf("%+v refused %v: %+v", role, path, why)
			}
		}
	}
	for _, path := range [][]string{{"connection", "list"}, {"connection", "add"}, {"connection", "remove"}} {
		for _, role := range []Holder{Agent(), Steward(), Human(RoleMember), Human(RoleViewer)} {
			if ok, _ := Decide(req(human, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestAMemberRunsTheConnectionVerbsAnOrgAdminNeeds(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"connection", "move"}, {"connection", "share"}, {"connection", "unshare"}, {"connection", "default"}} {
		if ok, why := Decide(req(human, path...), Human(RoleMember)); !ok {
			t.Fatalf("member refused %v: %+v: the host guard decides who administers the connection", path, why)
		}
		for _, role := range []Holder{Agent(), Steward(), Human(RoleViewer)} {
			if ok, _ := Decide(req(human, path...), role); ok {
				t.Fatalf("%s must not run %v", role, path)
			}
		}
	}
}

func TestOnlyTheOwnerRunsVaultVerbs(t *testing.T) {
	paths := [][]string{{"vault"}, {"vault", "list"}, {"vault", "set", "x"}, {"vault", "rotate"}, {"vault", "rm", "x"}, {"vault", "export"}}
	p := Principal{ID: "chat:1"}
	for _, role := range []Holder{Human(RoleOperator), Steward(), Human(RoleMember), Human(RoleViewer), Agent()} {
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
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, path...), Human(RoleOwner)); !ok {
			t.Fatalf("owner refused %v: %+v", path, why)
		}
	}
}

func TestMCPRegistryWritesAreOwnerOnly(t *testing.T) {
	p := Principal{ID: "chat:1"}
	for _, verb := range []string{"add", "remove", "restart", "import", "enable", "disable", "rule"} {
		for _, role := range []Holder{Human(RoleOperator), Agent(), Steward()} {
			if ok, _ := Decide(req(p, "mcp", verb), role); ok {
				t.Fatalf("role %v must not run mcp %s: the registry belongs to the owner", role, verb)
			}
		}
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, "mcp", verb), Human(RoleOwner)); !ok {
			t.Fatalf("owner must run mcp %+v: %+v", verb, why)
		}
	}
	if ok, why := Decide(req(p, "mcp", "list"), Human(RoleOperator)); !ok {
		t.Fatalf("operator must still read the registry: %+v", why)
	}
}

func TestASessionNeverPutsAVaultVerbToTheOperator(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Holder{Agent(), Steward()} {
		for _, path := range [][]string{{"vault", "list"}, {"vault", "set", "x"}, {"vault", "rotate"}, {"vault", "rm", "x"}, {"vault", "export"}} {
			if Escalable(req(session, path...), role) {
				t.Fatalf("a %s session may put %v to the operator", role, path)
			}
		}
	}
}

func TestAnAgentNeverAddsAPerson(t *testing.T) {
	session := SessionPrincipal("revue")
	for _, role := range []Holder{Agent(), Steward()} {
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
	if ok, why := Decide(request, Human(RoleOperator)); ok {
		t.Fatal("an identity of alex acted on a session of sam")
	} else if why.Kind != RefusalOtherPerson || why.Owner != "sam" || why.Person != "alex" {
		t.Fatalf("refusal = %+v, want both people named", why)
	}
	request.Person = "sam"
	if ok, why := Decide(request, Human(RoleOperator)); !ok {
		t.Fatalf("an identity of sam was refused its own session: %+v", why)
	}
	request.Person = ""
	if ok, why := Decide(request, Human(RoleOwner)); !ok {
		t.Fatalf("the local operator, acting for everyone, was refused: %+v", why)
	}
}

func TestOnlyOwnerAndOperatorRunAnOAuthSignIn(t *testing.T) {
	cases := []struct {
		role      Holder
		principal Principal
		runs      bool
	}{
		{Human(RoleOwner), Principal{ID: LocalPrincipal}, true},
		{Human(RoleOperator), Principal{ID: "chat:1"}, true},
		{Steward(), SessionPrincipal("s1"), false},
		{Human(RoleMember), Principal{ID: "device:1"}, false},
		{Human(RoleViewer), Principal{ID: "device:2"}, false},
		{Agent(), SessionPrincipal("s1"), false},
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
	if ok, why := Decide(r, Human(RoleOwner)); !ok {
		t.Fatalf("owner refused an undeclared plugin verb: %+v", why)
	}
	for _, role := range []Holder{Human(RoleOperator), Human(RoleMember), Human(RoleViewer)} {
		if ok, _ := Decide(r, role); ok {
			t.Fatalf("%s ran an undeclared plugin verb", role)
		}
	}
}

func TestSessionsDoNotRunAnUndeclaredPluginVerbNorAskForIt(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "read"}, Contributed: true}
	for _, role := range []Holder{Agent(), Steward()} {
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
	if ok, why := Decide(r, Agent()); !ok {
		t.Fatalf("agent refused a declared plugin verb: %+v", why)
	}
	r.Principal = Principal{ID: "chat:1"}
	if ok, _ := Decide(r, Human(RoleViewer)); ok {
		t.Fatal("viewer ran a declared contributed verb")
	}
}

func TestUndeclaredConnectorVerbIsNotPutToTheOperator(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "write"}, Contributed: true, Connector: ConnectorAsk}
	for _, role := range []Holder{Agent(), Steward()} {
		if Escalable(r, role) {
			t.Fatalf("%s may put an undeclared connector verb to the operator", role)
		}
	}
}

func TestUndeclaredConcernsContributedVerbsOnly(t *testing.T) {
	if Undeclared(Request{Path: []string{"session", "send"}}, Human(RoleMember)) {
		t.Fatal("an internal verb is not undeclared: its rules stand")
	}
	if Undeclared(Request{Contributed: true}, Human(RoleNone)) {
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
			if ok, why := Decide(r, Human(RoleViewer)); ok != tt.viewer {
				t.Fatalf("viewer = %v, want %v: %+v", ok, tt.viewer, why)
			}
			if ok, why := Decide(r, Human(RoleMember)); ok != tt.member {
				t.Fatalf("member = %v, want %v: %+v", ok, tt.member, why)
			}
			if ok, why := Decide(r, Agent()); ok != tt.agent {
				t.Fatalf("agent = %v, want %v: %+v", ok, tt.agent, why)
			}
		})
	}
}

func TestAPluginVerbDeclaredAdminIsRefusedToSessionsWhateverItsName(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"fakeplug", "wipe"}, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelAdmin}}
	for _, role := range []Holder{Agent(), Steward()} {
		if ok, why := Decide(r, role); ok {
			t.Fatalf("%s ran a plugin verb declared admin: %+v", role, why)
		}
		if Escalable(r, role) {
			t.Fatalf("%s may put a plugin verb declared admin to the operator", role)
		}
	}
	if ok, why := Decide(r, Human(RoleOperator)); !ok {
		t.Fatalf("operator refused a plugin verb declared admin: %+v", why)
	}
}

func declaredAt(resource contracts.Resource, level contracts.Level) *contracts.Access {
	return &contracts.Access{Resource: resource, Level: level}
}

func decideDeclared(role Holder, path []string, access *contracts.Access) (bool, Refusal) {
	return Decide(Request{Principal: Principal{ID: "chat:1"}, Path: path, Access: access}, role)
}

func TestAnAdministerDeclarationRunsForOwnerOperatorAndSteward(t *testing.T) {
	for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator), Steward()} {
		if ok, why := decideDeclared(role, []string{"session", "info"}, declaredAt("session", contracts.LevelAdmin)); !ok {
			t.Fatalf("%s refused a verb declared administer: %+v", role, why)
		}
	}
}

func TestEachRoleReachesExactlyItsLevels(t *testing.T) {
	allLevels := []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin}
	reach := []struct {
		role    Holder
		reached []contracts.Level
	}{
		{Human(RoleOwner), allLevels},
		{Human(RoleOperator), allLevels},
		{Steward(), allLevels},
		{Human(RoleMember), []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend}},
		{Agent(), []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend}},
		{Human(RoleViewer), []contracts.Level{contracts.LevelRead}},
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
	for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator), Steward(), Human(RoleMember), Agent(), Human(RoleViewer)} {
		if ok, why := decideDeclared(role, []string{"session", "info"}, declaredAt("session", contracts.Level(0))); ok || why.Kind != RefusalNoLevel {
			t.Fatalf("%s ran a verb declared at an unknown level: ok=%v %+v", role, ok, why)
		}
	}
}

func TestALevelAloneGrantsNothing(t *testing.T) {
	ok, why := decideDeclared(Human(RoleViewer), []string{"session", "send"}, declaredAt("session", contracts.LevelRead))
	want := Refusal{Kind: RefusalNeedsRole, Verb: "session send", Principal: "chat:1", Held: Human(RoleViewer), Needed: RoleMember}
	if ok || why != want {
		t.Fatalf("a viewer sent into a session on a read level: ok=%v %+v, want %+v", ok, why, want)
	}
}

func TestAContributedVerbIsNotJudgedByTheLevelTable(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"channel", "post"}, Contributed: true, Access: declaredAt(contracts.ResourceConnection, contracts.LevelWrite)}
	if ok, why := Decide(r, Agent()); !ok {
		t.Fatalf("agent refused a contributed verb declared write: %+v", why)
	}
}

func TestAConnectorVerbIsNotJudgedByTheLevelTable(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "read"}, Connector: ConnectorRead, Access: declaredAt(contracts.ResourceConnection, contracts.LevelWrite)}
	if ok, why := Decide(r, Agent()); !ok {
		t.Fatalf("agent refused a connector verb declared write: %+v", why)
	}
}

func TestTheLevelCheckOfSessionCreateReachesMemberAndAgentAtWriteAndRefusesAdminister(t *testing.T) {
	request := func(level contracts.Level) Request {
		return Request{Path: []string{"session", "create"}, Access: declaredAt("session", level)}
	}
	for _, role := range []Holder{Human(RoleMember), Agent()} {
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
		role      Holder
	}{
		{human, Human(RoleViewer)},
		{human, Human(RoleMember)},
		{human, Human(RoleOperator)},
		{human, Human(RoleOwner)},
		{session, Agent()},
		{session, Steward()},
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
		role      Holder
		reads     bool
		writes    bool
	}{
		{human, Human(RoleViewer), true, false},
		{human, Human(RoleMember), true, true},
		{human, Human(RoleOperator), true, true},
		{human, Human(RoleOwner), true, true},
		{session, Agent(), false, false},
		{session, Steward(), false, false},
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
		role      Holder
		reads     bool
		writes    bool
	}{
		{human, Human(RoleViewer), true, false},
		{human, Human(RoleMember), true, true},
		{human, Human(RoleOperator), true, true},
		{human, Human(RoleOwner), true, true},
		{session, Agent(), false, false},
		{session, Steward(), false, false},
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
		role      Holder
		reads     bool
		writes    bool
	}{
		{human, Human(RoleViewer), false, false},
		{human, Human(RoleMember), true, false},
		{human, Human(RoleOperator), true, false},
		{human, Human(RoleOwner), true, true},
		{session, Agent(), false, false},
		{session, Steward(), false, false},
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
	for _, role := range []Holder{Agent(), Steward()} {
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
	if ok, _ := Decide(req(session, "settings", "set"), Steward()); ok {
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
		ok, why := Decide(request, Agent())
		if ok {
			t.Fatalf("an agent was admitted to %v on its own session: approve, request-changes and merge belong to the operator", path)
		}
		if why.Kind != RefusalSessionAlone {
			t.Fatalf("refusal of %v = %+v, want the session reason RefusalSessionAlone", path, why)
		}
		if ok, why := Decide(Request{Path: path}, Human(RoleOwner)); !ok {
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
	if ok, why := Decide(follow, Human(RoleOwner)); !ok {
		t.Fatalf("owner refused to follow the session of sam: %+v", why)
	}
	if ok, why := Decide(follow, Human(RoleOperator)); ok || why.Kind != RefusalOtherPerson {
		t.Fatalf("operator followed the session of sam: ok=%v %+v, want refused as another person's session", ok, why)
	}
	send := Request{Principal: Principal{ID: "chat:1"}, Path: []string{"session", "send"}, Subject: Subject{Session: "revue", Person: "sam"}, Person: "alex"}
	for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator)} {
		if ok, why := Decide(send, role); ok || why.Kind != RefusalOtherPerson {
			t.Fatalf("%s sent to the session of sam: ok=%v %+v", role, ok, why)
		}
	}
}

func TestRoleNoneRefusesAnUnnamedCallOnADeclaredVerb(t *testing.T) {
	request := req(Principal{}, "session", "close")
	request.Access = &contracts.Access{Level: contracts.LevelAdmin}
	ok, why := Decide(request, Human(RoleNone))
	if ok || why.Kind != RefusalNoPrincipal {
		t.Fatalf("a call naming no identity ran a declared verb: ok=%v why=%+v", ok, why)
	}
}

func TestRoleNoneStillAllowsALinkedCallerOnADeclaredVerb(t *testing.T) {
	request := req(Principal{ID: "chat:1"}, "session", "close")
	request.Access = &contracts.Access{Level: contracts.LevelAdmin}
	if ok, why := Decide(request, Human(RoleNone)); !ok {
		t.Fatalf("a linked caller with no role table was refused: %+v", why)
	}
}

func TestRoleNoneRefusesAnUnnamedMutationEvenWithoutADeclaration(t *testing.T) {
	ok, why := Decide(req(Principal{}, "host", "rm"), Human(RoleNone))
	if ok || why.Kind != RefusalNoPrincipal {
		t.Fatalf("a call naming no identity ran a mutating verb it did not declare: ok=%v why=%+v", ok, why)
	}
}

func TestRoleNoneAllowsAnUnnamedReadOnlyCall(t *testing.T) {
	request := req(Principal{}, "session", "list")
	request.Access = &contracts.Access{Level: contracts.LevelRead}
	request.ReadOnly = true
	if ok, why := Decide(request, Human(RoleNone)); !ok {
		t.Fatalf("a call naming no identity was refused on a read-only verb: %+v", why)
	}
}

func TestAHumanOutsideTheRolesIsNoHolder(t *testing.T) {
	for _, role := range []Role{0, Role(9)} {
		if got := Human(role); got != (Holder{}) {
			t.Fatalf("Human(%d) = %v, want the zero holder that runs nothing", role, got)
		}
	}
	if Human(RoleNone) == (Holder{}) {
		t.Fatal("a human with no assignment is the zero holder")
	}
}

func TestTheNoneHolderIsNamedNone(t *testing.T) {
	if got := Human(RoleNone).String(); got != "none" {
		t.Fatalf("Human(RoleNone).String() = %q, want none", got)
	}
}

func TestGrantableToSessionIsStewardAlone(t *testing.T) {
	for _, name := range []string{"steward", "agent"} {
		holder, err := ParseSessionHolder(name)
		if err != nil {
			t.Fatalf("ParseSessionHolder(%q): %v", name, err)
		}
		if got, want := GrantableToSession(holder), name == "steward"; got != want {
			t.Fatalf("GrantableToSession(%q) = %v, want %v", name, got, want)
		}
	}
	if _, err := ParseSessionHolder("owner"); !errors.Is(err, ErrUnknownRole) {
		t.Fatalf("ParseSessionHolder(owner) = %v, want ErrUnknownRole", err)
	}
}
