package host

import (
	"context"
	"errors"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/connectioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func authzHub(t *testing.T, st *state.State, verbs ...[]string) *hub {
	t.Helper()
	return authzHubWithApprovals(t, st, nil, verbs...)
}

func authzHubWithApprovals(t *testing.T, st *state.State, approvals *approvaldesk.Desk, verbs ...[]string) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if approvals != nil {
		sessions := newSessionTable(clitext.NewMessages(), nil, nil)
		if err := mountApproveFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, approvals, consentOver(st, approvals), sessions, accessOver(t, st, sessions), nil); err != nil {
			t.Fatal(err)
		}
	}
	var sessionLeaves []contracts.Command
	var testVerbs [][]string
	for _, path := range verbs {
		if leaf, ok := sessionLeafOfPath(path); ok {
			sessionLeaves = append(sessionLeaves, leaf)
			continue
		}
		testVerbs = append(testVerbs, path)
	}
	for _, node := range testVerbNodes(t, testVerbs...) {
		if err := reg.Mount(contracts.Native(), node); err != nil {
			t.Fatal(err)
		}
	}
	if len(sessionLeaves) > 0 {
		if err := mountSessionFamily(reg, sessionLeaves...); err != nil {
			t.Fatal(err)
		}
	}
	h := authzHubOver(t, st, reg)
	h.approvals = approvals
	return h
}

func sessionLeafOfPath(path []string) (contracts.Command, bool) {
	if path[0] != nsSession {
		var none contracts.Command
		return none, false
	}
	return sessionAuthzLeaf(path[1])
}

func testVerbNodes(t *testing.T, verbs ...[]string) []contracts.TreeNode {
	t.Helper()
	families := make(map[string][]contracts.Command)
	var order []string
	for _, path := range verbs {
		if len(path) != 2 {
			t.Fatalf("test verb %v: only family and verb are mounted here", path)
		}
		if _, seen := families[path[0]]; !seen {
			order = append(order, path[0])
		}
		families[path[0]] = append(families[path[0]], contracts.Leaf(mustName(t, path[1]), contracts.EffectWrite, testVerbRun).Help(clitext.CmdParamHealthDeep))
	}
	nodes := make([]contracts.TreeNode, 0, len(order))
	for _, name := range order {
		nodes = append(nodes, contracts.Family(mustName(t, name), contracts.RoleOperator, families[name]...))
	}
	return nodes
}

func testVerbRun(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.DataResult("ran"), nil
}

func authzHubOver(t *testing.T, st *state.State, reg *cli.Registry) *hub {
	t.Helper()
	return testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func lifecycleHub(t *testing.T, st *state.State, approvals *approvaldesk.Desk) *hub {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(t.TempDir(), "state.json"), DefaultCmd: "banyan"}
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, options, st, sup, nil, approvals, newSessionTable(clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, reg)
	h.approvals = approvals
	return h
}

func authzState(t *testing.T, sessions []state.Session, roles map[string]string) *state.State {
	t.Helper()
	st, err := state.LoadState(t.TempDir() + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	for idx := range sessions {
		s := sessions[idx]
		if err := st.AddSessionInSlot(s, nil); err != nil {
			t.Fatal(err)
		}
	}
	for principal, role := range roles {
		if _, err := st.SetRole(principal, role, ""); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(principal, authz.SessionPrefix) || strings.HasPrefix(principal, authz.DevicePrefix) {
			continue
		}
		if err := st.AddPerson(organisation.Person{ID: "person-" + principal, Identities: []string{principal}}); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func TestASessionMayNotRewriteThePolicyItIsBoundBy(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := authzHubWithApprovals(t, st, testApprovals(t))
	_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"approve", "rule", "allow Bash(*)"})
	if err == nil {
		t.Fatal("a session must not widen the rules that decide its own tool calls")
	}
	if !strings.Contains(err.Error(), "approve rule") {
		t.Fatalf("refusal %q must name the verb", err)
	}
}

func TestTheOperatorSocketMayRunAnything(t *testing.T) {
	st := authzState(t, nil, nil)
	h := authzHubWithApprovals(t, st, testApprovals(t), []string{"vault", "rm"})
	for _, argv := range [][]string{{"approve", "rule", "allow Read(*)"}, {"vault", "rm"}} {
		if _, err := h.authorize(WithLocalOperator(context.Background()), argv); err != nil {
			t.Fatalf("the operator socket was refused %v: %v", argv, err)
		}
	}
}

func TestASessionMayNotSpeakForAnother(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	h := authzHubWithApprovals(t, st, testApprovals(t))
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	if _, err := h.authorize(ctx, []string{"approve", "ask", "--session", "revue", "--tool", "Bash"}); err != nil {
		t.Fatalf("a session must ask for itself: %v", err)
	}
	_, err := h.authorize(ctx, []string{"approve", "ask", "--session", "release", "--tool", "Bash"})
	if err == nil {
		t.Fatal("a session must not open an approval in another session's name")
	}
	if !strings.Contains(err.Error(), "release") || !strings.Contains(err.Error(), "revue") {
		t.Fatalf("refusal %q must name both sessions", err)
	}
}

func TestASessionAttachesItselfToAProjectButNotAnother(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}, {Name: "worker", Parent: "revue"}}, nil)
	var failures []error
	leaf := sessioncmd.OpenProject(func(verb string) contracts.Name { return cli.TreeName(verb, &failures) }, sessioncmd.LifecycleNeeds{})
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := errors.Join(append(failures, mountSessionFamily(reg, leaf))...); err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, reg)
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	adm, err := h.authorize(ctx, []string{"session", "open-project", "--name", "revue", "--project", "p"})
	if err != nil {
		t.Fatalf("a session must attach itself to a project: %v", err)
	}
	if adm.Session != "revue" {
		t.Fatalf("the attach of a session to a project is announced to %q, want its own session revue", adm.Session)
	}
	for _, other := range []string{"release", "worker"} {
		_, err := h.authorize(ctx, []string{"session", "open-project", "--name", other, "--project", "p"})
		if err == nil {
			t.Fatalf("a session must not attach %q to a project", other)
		}
		if !strings.Contains(err.Error(), other) || !strings.Contains(err.Error(), "revue") {
			t.Fatalf("refusal %q must name both sessions", err)
		}
	}
}

func TestSessionWatchAndAttachNeedAnIdentity(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	names, needs := testSessionLeafNames(), watchNeeds(clitext.NewMessages(), st, eventjournal.New(time.Now()))
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, sessioncmd.Watch(names, needs)); err != nil {
		t.Fatal(err)
	}
	if err := reg.MountNative(sessioncmd.Attach(names, needs)); err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, reg)
	for _, path := range [][]string{{"session", "watch", "--name", "revue"}, {"attach", "--name", "revue"}} {
		if _, err := h.authorize(context.Background(), path); err == nil {
			t.Fatalf("%v ran without an identity", path)
		}
	}
}

func TestASessionReachesTheSessionsItDelegated(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "lead"},
		{Name: "worker", Parent: "lead"},
		{Name: "grandchild", Parent: "worker"},
		{Name: "stranger"},
	}, nil)
	h := authzHub(t, st, []string{"session", "send"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	for _, target := range []string{"lead", "worker", "grandchild"} {
		if _, err := h.authorize(ctx, []string{"session", "send", "--name", target}); err != nil {
			t.Fatalf("lead was refused its own subtree at %q: %v", target, err)
		}
	}
	if _, err := h.authorize(ctx, []string{"session", "send", "--name", "stranger"}); err == nil {
		t.Fatal("lead must not alpha a session it did not delegate")
	}
}

func TestASessionClosesArchivesAndInterruptsItsDelegatesDirectly(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}}, nil)
	h := lifecycleHub(t, st, testApprovals(t))
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	for _, verb := range []string{"close", "archive", "interrupt"} {
		for _, target := range []string{"lead", "worker"} {
			adm, err := h.authorize(ctx, []string{"session", verb, "--name", target})
			if err != nil {
				t.Fatalf("lead was refused session %s on %q: %v", verb, target, err)
			}
			if adm.Means != admission.Direct {
				t.Fatalf("session %s on %q was admitted as %v, want direct", verb, target, adm.Means)
			}
		}
	}
}

func TestAStewardsLifecycleActsOnItsSubtreeAreAnnouncedAsSteward(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := lifecycleHub(t, st, testApprovals(t))
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	for _, verb := range []string{"close", "archive", "interrupt", "end"} {
		adm, err := h.authorize(ctx, []string{"session", verb, "--name", "worker"})
		if err != nil {
			t.Fatalf("steward was refused session %s on its worker: %v", verb, err)
		}
		if adm.Means != admission.Steward {
			t.Fatalf("steward session %s on its worker was admitted as %v, want steward", verb, adm.Means)
		}
	}
}

func TestASessionCannotCloseAnotherSessionWithoutTheOperatorsSay(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release"}}, nil)
	h := lifecycleHub(t, st, testApprovals(t))
	_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), []string{"session", "close", "--name", "release"})
	refusal, typed := errors.AsType[*admission.DeniedError](err)
	if !typed || refusal.Refusal.Kind != authz.RefusalOtherSession {
		t.Fatalf("closing a session outside the subtree without a desk: err = %v, want an other-session refusal", err)
	}
}

func TestASessionClosesAnotherSessionWhenTheOperatorAllowsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release"}}, nil)
		sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
		approvalTab := testApprovals(t, servedTo(sessionTab))
		h := lifecycleHub(t, st, approvalTab)
		h.asked = consentOver(st, approvalTab)
		results := make(chan error, 1)
		go func() {
			_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), []string{"session", "close", "--name", "release"})
			results <- err
		}()
		id := awaitPending(t, approvalTab, 1)[0].ID
		if !answerApproval(approvalTab, id, approval.Allow) {
			t.Fatal("the operator's allow did not reach the pending approval")
		}
		if err := <-results; err != nil {
			t.Fatalf("session close outside the subtree, allowed by the operator, was refused: %v", err)
		}
	})
}

func TestASessionCannotCloseASessionOfAnotherPersonEvenWithTheOperator(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release", Person: "sam"}}, nil)
		sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
		approvalTab := testApprovals(t, servedTo(sessionTab))
		h := lifecycleHub(t, st, approvalTab)
		h.asked = consentOver(st, approvalTab)
		results := make(chan error, 1)
		go func() {
			_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), []string{"session", "close", "--name", "release"})
			results <- err
		}()
		synctest.Wait()
		select {
		case err := <-results:
			if err == nil {
				t.Fatal("a session closed another person's session")
			}
		default:
			t.Fatal("a session asked the operator about another person's session")
		}
		if pending := approvalTab.Waiting(); len(pending) != 0 {
			t.Fatalf("another person's session put %d approval(s) to the operator", len(pending))
		}
	})
}

func TestANamelessSessionCloseIsRefusedAsUnnamed(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}}, nil)
	h := lifecycleHub(t, st, testApprovals(t))
	_, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead")), []string{"session", "close"})
	refusal, typed := errors.AsType[*admission.DeniedError](err)
	if !typed || refusal.Refusal.Kind != authz.RefusalSessionUnnamed {
		t.Fatalf("session close without a name: err = %v, want an unnamed refusal", err)
	}
}

func TestASessionReadsTheContextOfItsSubtreeOnly(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "lead"},
		{Name: "worker", Parent: "lead"},
		{Name: "stranger"},
	}, nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, sessioncmd.Context(testSessionLeafNames()("context"), sessioncmd.SteerNeeds{})); err != nil {
		t.Fatal(err)
	}
	h := authzHubOver(t, st, reg)
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("lead"))
	for _, target := range []string{"lead", "worker"} {
		if _, err := h.authorize(ctx, []string{"session", "context", "--name", target}); err != nil {
			t.Fatalf("lead was refused the context of its subtree at %q: %v", target, err)
		}
	}
	if _, err := h.authorize(ctx, []string{"session", "context", "--name", "stranger"}); err == nil {
		t.Fatal("lead must not read the context of a session it did not delegate")
	}
}

func TestASubtreeWalkTerminatesOnACycle(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "a", Parent: "b"},
		{Name: "b", Parent: "a"},
	}, nil)
	h := authzHub(t, st, []string{"session", "send"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("outsider"))
	if _, err := h.authorize(ctx, []string{"session", "send", "--name", "a"}); err == nil {
		t.Fatal("a cycle that reaches nobody must refuse")
	}
}

func TestTheFirstGrantMakesEveryOtherAccountAViewer(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "owner"})
	h := authzHub(t, st, []string{"vault", "rm"})
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), []string{"vault", "rm"}); err != nil {
		t.Fatalf("the owner was refused: %v", err)
	}
	_, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), []string{"vault", "rm"})
	if err == nil {
		t.Fatal("an unnamed account must be a viewer once the table holds anything")
	}
}

func TestAGatewayCannotClaimToBeTheOperatorSocketOrASession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"chat:1": "owner"})
	h := authzHub(t, st, []string{"vault", "rm"})
	for _, claim := range []string{authz.LocalPrincipal, authz.SessionPrefix + "revue"} {
		ctx := contracts.WithPrincipal(context.Background(), claim)
		if _, err := h.authorize(ctx, []string{"vault", "rm"}); err == nil {
			t.Fatalf("a gateway claiming %q was believed", claim)
		}
	}
}

func TestDispatchRefusesBeforeReachingTheRegistry(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	ran := false
	reg := cli.NewRegistry(clitext.NewMessages())
	approveRule := contracts.Leaf(mustName(t, "rule"), contracts.EffectWrite, func(context.Context, contracts.Input) (contracts.Result, error) {
		ran = true
		return contracts.DataResult("ran"), nil
	}).Help(clitext.CmdParamHealthDeep)
	if err := reg.Mount(contracts.Native(), contracts.Family(mustName(t, "approve"), contracts.RoleOperator, approveRule)); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
	if _, err := h.Dispatch(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"approve", "rule", "allow Bash(*)"}); err == nil {
		t.Fatal("Dispatch must refuse")
	}
	if ran {
		t.Fatal("the handler ran, so the refusal decided nothing")
	}
	if _, err := h.Dispatch(WithLocalOperator(context.Background()), []string{"approve", "rule", "allow Bash(*)"}); err != nil {
		t.Fatalf("the operator socket was refused: %v", err)
	}
	if !ran {
		t.Fatal("the operator's call never reached the handler")
	}
}

func TestAnUnknownVerbIsDispatchsErrorAndNotARefusal(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := authzHub(t, st, []string{"session", "send"})
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	if _, err := h.authorize(ctx, []string{"quantum", "entangle"}); err != nil {
		t.Fatalf("an unregistered verb must fall through to Dispatch, which names it: %v", err)
	}
}

func operatorRegistryForTest(t *testing.T) *cli.Registry {
	t.Helper()
	reg, _ := operatorRegistryWithConnectors(t, nil)
	return reg
}

func operatorRegistryWithConnectors(t *testing.T, hosted []*contracts.Connector) (*cli.Registry, hostDeps) {
	t.Helper()
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	dir := t.TempDir()
	st := state.NewState(dir + "/state.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: dir + "/state.json", DefaultCmd: "banyan", Connectors: hosted}
	reg, deps, err := buildTestRegistry(ctx, options, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	return reg, deps
}

func TestEverySessionNamingVerbIsClassified(t *testing.T) {
	reg, deps := operatorRegistryWithConnectors(t, []*contracts.Connector{connectorstest.New(t, "alpha").Connector()})
	if len(deps.connectors.families.Names()) == 0 {
		t.Fatal("the registry hosts no connector, so its verbs go unclassified")
	}
	specs, specsErr := reg.Specs(i18n.English)
	if specsErr != nil && !errors.Is(specsErr, clitext.ErrUndeclaredKey) {
		t.Fatal(specsErr)
	}
	for _, spec := range specs {
		verb := strings.Join(spec.Path, " ")
		for _, p := range spec.Params {
			if !classifiedArg(reg.Index(), spec.Path, p.Name) {
				t.Errorf("`%s --%s` names a session or a name without being mounted.", verb, p.Name)
			}
		}
	}
}

func classifiedArg(index cli.CommandIndex, path []string, param string) bool {
	_, mounted := index.Mounted(path)
	return mounted || (param != "name" && param != "session")
}

func TestASessionReachesOnlyItsOwnPullRequests(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "release"}}, nil)
	verbs := [][]string{
		{"session", "pr", "open", "--title", "t"},
		{"session", "pr", "status"},
		{"session", "pr", "checks"},
		{"session", "pr", "comments"},
	}
	verdicts := [][]string{
		{"session", "pr", "approve"},
		{"session", "pr", "request-changes"},
		{"session", "pr", "merge"},
	}
	h := authzHubOver(t, st, productionRegistry(t))
	ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue"))
	for _, verb := range verbs {
		own := append(slices.Clone(verb), "--name", "revue")
		if _, err := h.authorize(ctx, own); err != nil {
			t.Fatalf("a session was refused its own %v: %v", verb, err)
		}
		other := append(slices.Clone(verb), "--name", "release")
		if _, err := h.authorize(ctx, other); err == nil {
			t.Fatalf("a session may not run %v on another session", verb)
		}
		if _, err := h.authorize(WithLocalOperator(context.Background()), other); err != nil {
			t.Fatalf("the operator socket was refused %v: %v", verb, err)
		}
	}
	for _, verb := range verdicts {
		own := append(slices.Clone(verb), "--name", "revue")
		if _, err := h.authorize(ctx, own); err == nil {
			t.Fatalf("a session was admitted to %v on its own pull request, which the agent role does not reach", verb)
		}
		other := append(slices.Clone(verb), "--name", "release")
		if _, err := h.authorize(ctx, other); err == nil {
			t.Fatalf("a session was admitted to %v on another session", verb)
		}
		if _, err := h.authorize(WithLocalOperator(context.Background()), other); err != nil {
			t.Fatalf("the operator socket was refused %v: %v", verb, err)
		}
	}
}

func TestAGatewayCannotClaimTheIdentityOfAPairedDevice(t *testing.T) {
	st := authzState(t, nil, map[string]string{"device:0123": "owner", "chat:1": "owner"})
	h := authzHub(t, st, []string{"vault", "rm"})
	ctx := contracts.WithPrincipal(context.Background(), "device:0123")
	if _, err := h.authorize(ctx, []string{"vault", "rm"}); err == nil {
		t.Fatal("a gateway claiming the identity of an owner device was believed")
	}
}

func TestWithNoRoleTableAnUnlinkedGatewayRunsNoVerbAndTheLocalOperatorRunsConnectionVerbs(t *testing.T) {
	h := authzHubOver(t, authzState(t, nil, nil), productionRegistry(t))
	gateway := contracts.WithPrincipal(context.Background(), "chat:1")
	if _, err := h.authorize(gateway, []string{nsConnection, "list"}); err == nil {
		t.Fatal("with no role table a gateway account must not run a connection verb")
	}
	if _, err := h.authorize(gateway, []string{"session", "list"}); !errors.Is(err, admission.ErrIdentityUnlinked) {
		t.Fatalf("with no role table an unlinked gateway ran a verb or gave %v, want an unlinked identity refused", err)
	}
	if _, err := h.authorize(WithLocalOperator(context.Background()), []string{nsConnection, "list"}); err != nil {
		t.Fatalf("the local operator must run a connection verb with no role table: %v", err)
	}
}

func answerHub(t *testing.T, roles map[string]string, pending map[string]approval.Request) *hub {
	t.Helper()
	st := authzState(t, nil, roles)
	ids := slices.Sorted(maps.Keys(pending))
	approvals := testApprovals(t, named(ids...))
	h := authzHubWithApprovals(t, st, approvals)
	for _, id := range ids {
		askAndWait(t, approvals, "", pending[id])
	}
	return h
}

func TestOnlyOwnerAndOperatorLeaveAStandingAnswer(t *testing.T) {
	h := answerHub(t, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "member"}, nil)
	args := []string{"approve", "allow", "abc", "--session", "revue"}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), args); err == nil {
		t.Fatal("a member must not leave a standing answer with --session")
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), args); err != nil {
		t.Fatalf("an operator may leave a standing answer: %v", err)
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), args); err != nil {
		t.Fatalf("an owner may leave a standing answer: %v", err)
	}
	if _, err := h.authorize(WithLocalOperator(context.Background()), args); err != nil {
		t.Fatalf("the local operator may leave a standing answer: %v", err)
	}
}

func TestAMemberAnswersNoApproval(t *testing.T) {
	h := answerHub(t, map[string]string{"chat:3": "member"}, nil)
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:3"), []string{"approve", "allow", "abc"}); err == nil {
		t.Fatal("a member must not answer an approval")
	}
}

func TestOnlyTheOwnerAnswersARequestAboutDevicesOrRoles(t *testing.T) {
	pending := map[string]approval.Request{"abc": {Tool: "Bash", Subject: "herrscher role grant --principal chat:9 --role owner"}}
	h := answerHub(t, map[string]string{"chat:1": "owner", "chat:2": "operator", "chat:3": "operator"}, pending)
	for _, claim := range []string{"chat:2", "chat:3"} {
		ctx := contracts.WithPrincipal(context.Background(), claim)
		if _, err := h.authorize(ctx, []string{"approve", "deny", "abc"}); err == nil {
			t.Fatalf("%s must not decide a request about herrscher's roles", claim)
		}
		if _, err := h.authorize(ctx, []string{"approve", "allow", "abc"}); err == nil {
			t.Fatalf("%s must not allow a request about herrscher's roles", claim)
		}
	}
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), []string{"approve", "allow", "abc"}); err != nil {
		t.Fatalf("the owner decides a request about herrscher's roles: %v", err)
	}
}

func TestOnlyTheOwnerPicksTheAnswerOfARequestAboutDevicesOrRoles(t *testing.T) {
	pending := map[string]approval.Request{"abc": {Tool: "Bash", Subject: "herrscher device approve ABCDE-FGHJK"}}
	h := answerHub(t, map[string]string{"chat:1": "owner", "chat:2": "operator"}, pending)
	h.reg = productionRegistry(t)
	for _, scope := range []approvaldesk.Scope{approvaldesk.Once, approvaldesk.Refused} {
		args := []string{nsSession, "pick", "--name", "revue", "--value", approvalview.Pick("abc", scope)}
		if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:2"), args); err == nil {
			t.Fatalf("an operator must not send %v about herrscher's devices through session pick", args)
		}
		if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), args); err != nil {
			t.Fatalf("the owner picks the answer of a request about herrscher's devices: %v", err)
		}
	}
}

func TestAGatewayWithoutARoleTableCannotAnswerOnBehalfOfThePerson(t *testing.T) {
	h := answerHub(t, nil, nil)
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), []string{"approve", "allow", "abc", "--session", "revue"}); err == nil {
		t.Fatal("with no role table a gateway must not leave a standing answer")
	}
}

func TestAGuestSessionActsWithViewerRights(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "support", Guest: true}, {Name: "revue"}}, nil)
	h := authzHub(t, st)
	if got := roleOfHub(t, h, authz.SessionPrincipal("support")); got != authz.Human(authz.RoleViewer) {
		t.Fatalf("guest session role = %q, want viewer", got)
	}
	if got := roleOfHub(t, h, authz.SessionPrincipal("revue")); got != authz.Agent() {
		t.Fatalf("owned session role = %q, want agent", got)
	}
}

func declaredSessionHub(t *testing.T, st *state.State) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	var sessionLeaves []contracts.Command
	for _, spec := range []struct {
		verb   string
		effect contracts.Effect
	}{{"send", contracts.EffectSend}, {"close", contracts.EffectAdmin}} {
		leaf := contracts.Leaf(mustName(t, spec.verb), spec.effect, testVerbRun).Help(clitext.CmdParamHealthDeep).ValueParam("name", clitext.CmdParamSessionName, false).Access(authz.SessionResource)
		sessionLeaves = append(sessionLeaves, leaf)
	}
	if err := mountSessionFamily(reg, sessionLeaves...); err != nil {
		t.Fatal(err)
	}
	return authzHubOver(t, st, reg)
}

func TestAnUnnamedCallIsRefusedOnDeclaredSessionVerbs(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release"}}, nil)
	h := declaredSessionHub(t, st)
	for _, args := range [][]string{{nsSession, "send", "--name", "release"}, {nsSession, "close", "--name", "release"}} {
		_, err := h.authorize(context.Background(), args)
		denied, typed := errors.AsType[*admission.DeniedError](err)
		if !typed || denied.Refusal.Kind != authz.RefusalNoPrincipal {
			t.Fatalf("%v with no identity: err = %v, want a no-principal refusal", args, err)
		}
	}
}

func TestTheLocalOperatorStillRunsDeclaredSessionVerbs(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release"}}, nil)
	h := declaredSessionHub(t, st)
	for _, args := range [][]string{{nsSession, "send", "--name", "release"}, {nsSession, "close", "--name", "release"}} {
		if _, err := h.authorize(WithLocalOperator(context.Background()), args); err != nil {
			t.Fatalf("the local operator's internal call %v was refused: %v", args, err)
		}
	}
}

func TestAnUnnamedCloseAndArchiveAreRefusedOnTheProductionRegistry(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "lead"}, {Name: "release"}}, nil)
	h := authzHubOver(t, st, operatorRegistryForTest(t))
	for _, verb := range []string{"close", "archive"} {
		_, err := h.authorize(context.Background(), []string{nsSession, verb, "--name", "release"})
		denied, typed := errors.AsType[*admission.DeniedError](err)
		if !typed || denied.Refusal.Kind != authz.RefusalNoPrincipal {
			t.Fatalf("session %s with no identity: err = %v, want a no-principal refusal", verb, err)
		}
	}
}

func roleLessInstallWithLinkedHuman(t *testing.T) *state.State {
	t.Helper()
	st := authzState(t, nil, nil)
	if err := st.AddPerson(organisation.Person{ID: "person-chat:1", Identities: []string{"chat:1"}}); err != nil {
		t.Fatal(err)
	}
	return st
}

func assertRefusedBeforeRunning(t *testing.T, h *hub, args []string, want error) {
	t.Helper()
	_, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), args)
	if !errors.Is(err, want) {
		t.Fatalf("%v by a linked human on a role-less install: err = %v, want %v", args, err, want)
	}
}

func TestRoleLessInstallRefusesALinkedHumanOnConnectionVerbs(t *testing.T) {
	h := authzHubOver(t, roleLessInstallWithLinkedHuman(t), productionRegistry(t))
	assertRefusedBeforeRunning(t, h, []string{nsConnection, "list"}, connectioncmd.ErrNeedsOperator)
}

func TestRoleLessInstallAdmitsALinkedHumanOnAMutatingVerb(t *testing.T) {
	h := authzHub(t, roleLessInstallWithLinkedHuman(t), []string{"vault", "rm"})
	if _, err := h.authorize(contracts.WithPrincipal(context.Background(), "chat:1"), []string{"vault", "rm"}); err != nil {
		t.Fatalf("a linked human on a role-less install was refused a plain verb: %v", err)
	}
}

func TestAnUnnamedCallOnAnIdentityVerbIsRefusedBeforeDecide(t *testing.T) {
	h := authzHubOver(t, authzState(t, nil, nil), productionRegistry(t))
	_, err := h.authorize(context.Background(), []string{nsConnection, "list"})
	if !errors.Is(err, connectioncmd.ErrNeedsOperator) {
		t.Fatalf("connection list with no identity: err = %v, want %v", err, connectioncmd.ErrNeedsOperator)
	}
}

func TestASessionCreateWithApprovalsIsPutToAPerson(t *testing.T) {
	reg := operatorRegistryForTest(t)
	if !approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: "herrscher session create x --approvals bypass"}, reg.Index()) {
		t.Fatal("session create with --approvals must need a person")
	}
	if approval.RequiresHuman(approval.Request{Tool: "Bash", Subject: "herrscher session create x"}, reg.Index()) {
		t.Fatal("session create without --approvals must not need a person")
	}
}
