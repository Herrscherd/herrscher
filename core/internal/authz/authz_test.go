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

func TestOwnerRunsEverything(t *testing.T) {
	for _, path := range [][]string{{"session", "set-budget"}, {"session", "set-mode"}} {
		if ok, why := Decide(req(Principal{ID: LocalPrincipal}, path...), Human(RoleOwner)); !ok {
			t.Fatalf("owner refused %v: %+v", path, why)
		}
	}
}

func TestViewerReadsAndNothingElse(t *testing.T) {
	p := Principal{ID: "chat:1"}
	if ok, why := Decide(Request{Principal: p, Path: []string{"session", "list"}, Rule: readRule()}, Human(RoleViewer)); !ok {
		t.Fatalf("viewer must run the mounted read session list: %+v", why)
	}
	if ok, _ := Decide(req(p, "session", "send"), Human(RoleViewer)); ok {
		t.Fatal("viewer must not run session send")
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
		{"memory", "restore"},
	}
	for _, path := range allowed {
		if ok, why := Decide(req(p, path...), Agent()); !ok {
			t.Fatalf("agent refused %v: %+v", path, why)
		}
	}
	refused := [][]string{
		{"skill", "approve"},
		{"session", "set-budget"},
		{"session", "set-compact"},
	}
	for _, path := range refused {
		if ok, _ := Decide(req(p, path...), Agent()); ok {
			t.Fatalf("agent must not run %v", path)
		}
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
	own := Request{Principal: p, Path: []string{"memory", "restore"}, Subject: Subject{Session: "revue", InSubtree: true}}
	if ok, why := Decide(own, Agent()); !ok {
		t.Fatalf("a session must reach itself: %+v", why)
	}
	child := Request{Principal: p, Path: []string{"memory", "restore"}, Subject: Subject{Session: "revue-worker", InSubtree: true}}
	if ok, why := Decide(child, Agent()); !ok {
		t.Fatalf("a session must reach a session it delegated: %+v", why)
	}
	cousin := Request{Principal: p, Path: []string{"memory", "restore"}, Subject: Subject{Session: "release", InSubtree: false}}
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
	if ok, _ := Decide(req(Principal{ID: "chat:1"}, "agent", "create"), Human(RoleNone)); !ok {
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

func TestASessionIsNeverAHumanHolderWhateverItIsGranted(t *testing.T) {
	principal := SessionPrincipal("revue")
	grants := []Holder{Human(RoleOwner), Human(RoleOperator), Human(RoleMember), Human(RoleViewer), Steward()}
	for _, grant := range grants {
		got := HolderOf(principal, map[string]Holder{principal.ID: grant})
		if got != Agent() && got != Steward() {
			t.Errorf("HolderOf(session granted %v) = %v, want agent or steward: a session is never a human", grant, got)
		}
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
		rule    Rule
	}{
		{[]string{"session", "list"}, runs, runs, readRule()},
		{[]string{"session", "set-budget"}, asks, runs, Rule{}},
		{[]string{"session", "info"}, runs, runs, readRule()},
		{[]string{"acme", "leaf"}, never, never, Rule{Mounted: true, Role: contracts.RoleMember, Level: contracts.LevelWrite, Sessions: contracts.SessionNever, Stewards: contracts.SessionNever}},
	}
	verdict := func(role Holder, path []string, rule Rule) int {
		request := req(session, path...)
		request.Rule = rule
		if ok, _ := Decide(request, role); ok {
			return runs
		}
		if Escalable(request, role) {
			return asks
		}
		return never
	}
	for _, tc := range cases {
		if got := verdict(Agent(), tc.path, tc.rule); got != tc.agent {
			t.Errorf("agent %v = %d, want %d (0 runs, 1 asks, 2 never)", tc.path, got, tc.agent)
		}
		if got := verdict(Steward(), tc.path, tc.rule); got != tc.steward {
			t.Errorf("steward %v = %d, want %d (0 runs, 1 asks, 2 never)", tc.path, got, tc.steward)
		}
	}
}

func TestANeverVerbSaysEvenApprovalWillNotRunIt(t *testing.T) {
	mounted := Request{Principal: SessionPrincipal("revue"), Path: []string{"acme", "leaf"}, Rule: Rule{Mounted: true, Role: contracts.RoleMember, Level: contracts.LevelWrite, Sessions: contracts.SessionNever, Stewards: contracts.SessionNever}}
	if _, why := Decide(mounted, Agent()); why.Kind != RefusalNeverForSession {
		t.Fatalf("refusal = %+v, want a verb no approval runs", why)
	}
	_, why := Decide(req(SessionPrincipal("revue"), "agent", "create"), Agent())
	if why.Kind != RefusalSessionAlone {
		t.Fatalf("refusal = %+v, want the session reason that names the steward role", why)
	}
}

func lifecycleRule() Rule {
	return Rule{Mounted: true, Role: contracts.RoleOperator, Level: contracts.LevelWrite, Sessions: contracts.SessionAll, Stewards: contracts.SessionAll, Lifecycle: true}
}

func TestAStewardsLifecycleRunIsAStewardActThoughAnAgentRunsItToo(t *testing.T) {
	request := Request{Principal: SessionPrincipal("lead"), Path: []string{"acme", "stop"}, Rule: lifecycleRule()}
	if !StewardAct(Steward(), request) {
		t.Fatal("a steward's lifecycle run is announced as a direct one")
	}
	request.Rule.Lifecycle = false
	if StewardAct(Steward(), request) {
		t.Fatal("a steward's run of a leaf every agent runs is announced as a steward act")
	}
}

func TestARefusedVerbIsPutToTheOperatorOnlyWhenNothingElseForbidsIt(t *testing.T) {
	session := SessionPrincipal("revue")
	lifecycle := lifecycleRule()
	cases := []struct {
		name string
		req  Request
		role Holder
		want bool
	}{
		{"a verb the agent is denied", req(session, "session", "set-budget"), Agent(), true},
		{"a verb no list names", req(session, "agent", "create"), Agent(), true},
		{"a mounted family the session never runs", Request{Principal: session, Path: []string{"acme", "leaf"}, Rule: Rule{Mounted: true, Role: contracts.RoleMember, Level: contracts.LevelWrite, Sessions: contracts.SessionNever, Stewards: contracts.SessionNever}}, Agent(), false},
		{"a verb the agent already runs", Request{Principal: session, Path: []string{"session", "list"}, Rule: readRule()}, Agent(), false},
		{"a verb outside the subtree that is not a lifecycle verb", Request{Principal: session, Path: []string{"session", "send"}, Subject: Subject{Session: "other"}}, Agent(), false},
		{"a human viewer", req(Principal{ID: "chat:1"}, "session", "set-budget"), Human(RoleViewer), false},
		{"a lifecycle leaf outside the subtree", Request{Principal: session, Path: []string{"acme", "stop"}, Rule: lifecycle, Subject: Subject{Session: "other"}}, Agent(), true},
		{"a contributed lifecycle leaf outside the subtree", Request{Principal: session, Path: []string{"acme", "stop"}, Rule: lifecycle, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelWrite}, Subject: Subject{Session: "other"}}, Agent(), false},
		{"a lifecycle leaf on the session of another person", Request{Principal: session, Person: "ana", Path: []string{"acme", "stop"}, Rule: lifecycle, Subject: Subject{Session: "other", Person: "bob"}}, Agent(), false},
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

func TestSetBudgetAndSendStayOutOfReachOutsideTheSubtree(t *testing.T) {
	for _, role := range []Holder{Agent(), Steward()} {
		for _, path := range [][]string{{"session", "set-budget"}, {"session", "send"}} {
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

func TestSetBudgetInItsOwnSubtreeStaysPutToTheOperatorForAnAgent(t *testing.T) {
	request := Request{Principal: SessionPrincipal("revue"), Path: []string{"session", "set-budget"}, Subject: Subject{Session: "revue", InSubtree: true}}
	if ok, _ := Decide(request, Agent()); ok {
		t.Fatal("an agent ran set-budget on its own session")
	}
	if !Escalable(request, Agent()) {
		t.Fatal("an agent's set-budget on its own session is no longer put to the operator")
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
		"memory restore",
		"session set-title",
	}
	def, _ := definitionOf(Agent())
	for _, verb := range def.allow {
		want := slices.Contains(writes, verb)
		if got := Writes(Request{Path: strings.Fields(verb)}); got != want {
			t.Errorf("Writes(%q) = %v, want %v", verb, got, want)
		}
	}
	if !Writes(Request{Path: []string{"acmechat", "channel", "comments"}, Contributed: true}) {
		t.Error("a plugin's verb that declared nothing is taken for a read from its name")
	}
	if Writes(Request{Path: []string{"acmechat", "channel", "read"}, Contributed: true, ReadOnly: true}) {
		t.Error("a plugin's verb declared read only counts as a write")
	}
	if Writes(Request{Path: []string{"session", "get-mode"}}) {
		t.Error("get-mode counts as a write")
	}
}

func TestAViewerReadsWhatASessionReadsAndWritesNothing(t *testing.T) {
	human := Principal{ID: "chat:1"}
	for _, path := range [][]string{{"session", "list"}} {
		if ok, why := Decide(Request{Principal: human, Path: path, Rule: readRule()}, Human(RoleViewer)); !ok {
			t.Errorf("viewer refused %v: %+v", path, why)
		}
		if Writes(Request{Path: path}) {
			t.Errorf("%v counts as a write", path)
		}
	}
	for _, path := range [][]string{{"session", "send"}, {"session", "issue", "open"}, {"session", "pr", "reply"}} {
		if !Writes(Request{Path: path}) {
			t.Errorf("%v does not count as a write", path)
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

type gate struct {
	role     contracts.Role
	sessions contracts.SessionAccess
	stewards contracts.SessionAccess
	level    contracts.Level
}

func (g gate) rule() Rule {
	return Rule{Mounted: true, Role: g.role, Sessions: g.sessions, Stewards: g.stewards, Level: g.level}
}

func TestAMountedVerbIsGatedByItsRuleAlone(t *testing.T) {
	session := SessionPrincipal("s1")
	human := Principal{ID: "chat:42"}
	read := gate{contracts.RoleViewer, contracts.SessionReads, contracts.SessionAll, contracts.LevelRead}
	ask := gate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks, contracts.LevelWrite}
	send := gate{contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll, contracts.LevelSend}
	operatorOnly := gate{contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever, contracts.LevelAdmin}
	cases := []struct {
		role      Holder
		principal Principal
		gate      gate
		runs      bool
		escalable bool
	}{
		{Agent(), session, read, true, false},
		{Agent(), session, ask, false, true},
		{Agent(), session, operatorOnly, false, false},
		{Steward(), session, read, true, false},
		{Steward(), session, ask, false, true},
		{Steward(), session, operatorOnly, false, false},
		{Agent(), session, send, true, false},
		{Steward(), session, send, true, false},
		{Human(RoleViewer), human, send, false, false},
		{Human(RoleMember), human, send, false, false},
		{Human(RoleOperator), human, send, true, false},
		{Human(RoleViewer), human, read, true, false},
		{Human(RoleViewer), human, ask, false, false},
		{Human(RoleViewer), human, operatorOnly, false, false},
		{Human(RoleMember), human, ask, false, false},
		{Human(RoleMember), human, operatorOnly, false, false},
		{Human(RoleOperator), human, ask, true, false},
		{Human(RoleOperator), human, operatorOnly, true, false},
		{Human(RoleOwner), human, operatorOnly, true, false},
	}
	for _, tc := range cases {
		req := Request{Principal: tc.principal, Path: []string{"agenda", "invite"}, Rule: tc.gate.rule()}
		if runs, _ := Decide(req, tc.role); runs != tc.runs {
			t.Errorf("%s on a %+v verb runs %v, want %v", tc.role, tc.gate, runs, tc.runs)
		}
		if escalable := Escalable(req, tc.role); escalable != tc.escalable {
			t.Errorf("%s on a %+v verb is escalable %v, want %v", tc.role, tc.gate, escalable, tc.escalable)
		}
	}
}

func TestAMountedWriteNeverRunsAsAContributedOne(t *testing.T) {
	ask := gate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks, contracts.LevelWrite}
	req := Request{Principal: SessionPrincipal("s1"), Path: []string{"drive", "write"}, Contributed: true, Rule: ask.rule()}
	if runs, _ := Decide(req, Agent()); runs {
		t.Fatal("a mounted write ran for the agent role because its family looked contributed")
	}
	operatorOnly := gate{contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever, contracts.LevelAdmin}
	_, why := Decide(Request{Principal: SessionPrincipal("s1"), Path: []string{"drive", "grant"}, Rule: operatorOnly.rule()}, Steward())
	if why.Kind != RefusalNeverForSession {
		t.Fatalf("refusal = %+v, want the operator-only reason", why)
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
		req := Request{Principal: tc.principal, Path: []string{"oauthdrive", "add"}, Rule: gate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks, contracts.LevelWrite}.rule()}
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
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "write"}, Contributed: true, Rule: gate{contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks, contracts.LevelWrite}.rule()}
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

func TestAPluginAdminVerbOnItsMountedRuleIsNeverForSessions(t *testing.T) {
	rule := Rule{Mounted: true, Role: contracts.RoleOperator, Sessions: contracts.SessionAsks, Stewards: contracts.SessionAsks, Level: contracts.LevelWrite}
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"fakeplug", "wipe"}, Contributed: true, Access: &contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelAdmin}, Rule: rule}
	for _, role := range []Holder{Agent(), Steward()} {
		ok, why := Decide(r, role)
		if ok || why.Kind != RefusalNeverForSession {
			t.Fatalf("%s: ok=%v refusal=%+v, want the plugin admin verb refused as never for sessions", role, ok, why)
		}
		if Escalable(r, role) {
			t.Fatalf("%s may put a plugin admin verb to the operator", role)
		}
	}
	for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator)} {
		if ok, why := Decide(r, role); !ok {
			t.Fatalf("%s refused a plugin admin verb: %+v", role, why)
		}
	}
}

func declaredAt(resource contracts.Resource, level contracts.Level) *contracts.Access {
	return &contracts.Access{Resource: resource, Level: level}
}

func decideDeclared(role Holder, path []string, access *contracts.Access) (bool, Refusal) {
	return Decide(Request{Principal: Principal{ID: "chat:1"}, Path: path, Access: access}, role)
}

func readRule() Rule {
	return Rule{Mounted: true, Role: contracts.RoleViewer, Level: contracts.LevelRead, Sessions: contracts.SessionAll, Stewards: contracts.SessionAll}
}

func decideReadAt(role Holder, level contracts.Level) (bool, Refusal) {
	rule := readRule()
	rule.Level = level
	return Decide(Request{Principal: Principal{ID: "chat:1"}, Path: []string{"session", "list"}, Rule: rule}, role)
}

func TestAnAdministerDeclarationRunsForOwnerOperatorAndSteward(t *testing.T) {
	for _, role := range []Holder{Human(RoleOwner), Human(RoleOperator), Steward()} {
		if ok, why := decideDeclared(role, []string{"session", "watch"}, declaredAt("session", contracts.LevelAdmin)); !ok {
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
			ok, why := decideReadAt(entry.role, level)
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
		if ok, why := decideReadAt(role, contracts.Level(0)); ok || why.Kind != RefusalNoLevel {
			t.Fatalf("%s ran a verb declared at an unknown level: ok=%v %+v", role, ok, why)
		}
	}
}

func TestALevelAloneGrantsNothing(t *testing.T) {
	ok, why := decideDeclared(Human(RoleViewer), []string{"memory", "restore"}, declaredAt("memory", contracts.LevelRead))
	want := Refusal{Kind: RefusalNeedsRole, Verb: "memory restore", Principal: "chat:1", Held: Human(RoleViewer), Needed: RoleMember}
	if ok || why != want {
		t.Fatalf("a viewer restored memory on a read level: ok=%v %+v, want %+v", ok, why, want)
	}
}

func TestAContributedVerbIsNotJudgedByTheLevelTable(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"channel", "post"}, Contributed: true, Access: declaredAt(contracts.ResourceConnection, contracts.LevelWrite)}
	if ok, why := Decide(r, Agent()); !ok {
		t.Fatalf("agent refused a contributed verb declared write: %+v", why)
	}
}

func TestAMountedVerbIsNotJudgedByItsAccessLevel(t *testing.T) {
	r := Request{Principal: SessionPrincipal("revue"), Path: []string{"drive", "read"}, Rule: gate{contracts.RoleViewer, contracts.SessionReads, contracts.SessionAll, contracts.LevelRead}.rule(), Access: declaredAt(contracts.ResourceConnection, contracts.LevelWrite)}
	if ok, why := Decide(r, Agent()); !ok {
		t.Fatalf("agent refused a connector verb declared write: %+v", why)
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
	request := req(Principal{}, "session", "set-budget")
	request.Access = &contracts.Access{Level: contracts.LevelAdmin}
	ok, why := Decide(request, Human(RoleNone))
	if ok || why.Kind != RefusalNoPrincipal {
		t.Fatalf("a call naming no identity ran a declared verb: ok=%v why=%+v", ok, why)
	}
}

func TestRoleNoneStillAllowsALinkedCallerOnADeclaredVerb(t *testing.T) {
	request := req(Principal{ID: "chat:1"}, "session", "set-budget")
	request.Access = &contracts.Access{Level: contracts.LevelAdmin}
	if ok, why := Decide(request, Human(RoleNone)); !ok {
		t.Fatalf("a linked caller with no role table was refused: %+v", why)
	}
}

func TestRoleNoneRefusesAnUnnamedMutationEvenWithoutADeclaration(t *testing.T) {
	ok, why := Decide(req(Principal{}, "agent", "create"), Human(RoleNone))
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

func TestAMountedLeafWithoutResourceIsJudgedAtTheLevelOfItsEffectUnlessItIsSelf(t *testing.T) {
	cases := []struct {
		name    string
		holder  Holder
		session string
		rule    Rule
		allowed bool
	}{
		{"viewer writes", Human(RoleViewer), "", Rule{Mounted: true, Role: contracts.RoleViewer, Level: contracts.LevelWrite}, false},
		{"viewer writes on itself", Human(RoleViewer), "", Rule{Mounted: true, Role: contracts.RoleViewer, Level: contracts.LevelWrite, Self: true}, true},
		{"member administers", Human(RoleMember), "", Rule{Mounted: true, Role: contracts.RoleMember, Level: contracts.LevelAdmin}, false},
		{"session administers", Agent(), "revue", Rule{Mounted: true, Role: contracts.RoleViewer, Sessions: contracts.SessionAll, Level: contracts.LevelAdmin}, false},
	}
	for _, tc := range cases {
		request := Request{Principal: Principal{ID: "chat:1", Session: tc.session}, Path: []string{"acme", "leaf"}, Rule: tc.rule}
		ok, why := Decide(request, tc.holder)
		if ok != tc.allowed {
			t.Fatalf("%s: allowed = %v (%+v), want %v", tc.name, ok, why, tc.allowed)
		}
		if !tc.allowed && (why.Kind != RefusalNoLevel || why.Level != tc.rule.Level) {
			t.Fatalf("%s: refusal %+v, want RefusalNoLevel at %v", tc.name, why, tc.rule.Level)
		}
	}
}
