//go:build !windows

package host

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type escalationRig struct {
	store     *state.State
	approvals *approvalTable
	sessions  *sessionTable
	socket    string
	socketS2  string
	hub       *hub
	envFile   string
	events    *eventLog
}

type eventLog struct {
	mu     sync.Mutex
	notice []string
}

func (l *eventLog) publish(session string, event contracts.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.notice = append(l.notice, session+": "+eventText(event))
}

func (l *eventLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.notice)
}

func newEscalationRig(t *testing.T) escalationRig {
	t.Helper()
	return newEscalationRigOn(t, nil)
}

func newEscalationRigOn(t *testing.T, publish func(string, contracts.Event)) escalationRig {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for _, name := range []string{"s1", "s2"} {
		if addErr := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: name}, nil); addErr != nil {
			t.Fatalf("AddSession: %v", addErr)
		}
	}
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("# kept\nHERRSCHER_BACKEND=banyan\nGATEWAY_BOT_TOKEN=s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(clitext.NewMessages())
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard).withRules(st)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	if publish != nil {
		sessionTab.register("s1", newApprovalStreamDriver(publish))
	}
	if approveErr := mountApproveFamily(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvalTab, sessionTab, nil); approveErr != nil {
		t.Fatalf("mountApproveFamily: %v", approveErr)
	}
	if err := registerVerbs(reg, mustCmd(contracts.New("session", "send").Param(paramName, "", true).Param("text", "", true).Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("sent"), nil
	}))); err != nil {
		t.Fatal(err)
	}
	if err := registerVerbs(reg, mustCmd(sessionPickVerb(clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))); err != nil {
		t.Fatal(err)
	}
	mountConfigFamily(t, reg, envFile)
	notices := &noticeSlot{}
	mountEnvFamily(t, reg, envFile, notices)
	mountProbeVerb(t, reg)
	desk := newApprovalDesk(newHostMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, approvalTab, sessionTab)
	events := &eventLog{}
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, desk: desk, approvals: approvalTab, sessions: sessionTab, live: make(map[string]liveSession), eventPublisher: events.publish, selfRestarts: newSelfRestarts(st)})
	notices.bind(h.announce)
	socket := testSocketPath(t, "s1.sock")
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	serveTestCommandSocket(ctx, t, isolatedRuntimeDir(t), socket, asSession{disp: h, session: "s1", lang: h.sessionLanguageSource("s1"), messages: clitext.NewMessages()}, defaultCommandReadTimeout)
	socketS2 := testSocketPath(t, "s2.sock")
	serveTestCommandSocket(ctx, t, isolatedRuntimeDir(t), socketS2, asSession{disp: h, session: "s2", lang: h.sessionLanguageSource("s2"), messages: clitext.NewMessages()}, defaultCommandReadTimeout)
	return escalationRig{store: st, approvals: approvalTab, sessions: sessionTab, socket: socket, socketS2: socketS2, envFile: envFile, events: events, hub: h}
}

func (r escalationRig) dispatchAsync(t *testing.T, argv []string) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, _, err := dispatchLiveCommand(t.Context(), newHostMessages(), isolatedRuntimeDir(t), r.socket, argv)
		done <- err
	}()
	return done
}

func (r escalationRig) dispatchAsyncFrom(t *testing.T, socket string, argv []string) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, _, err := dispatchLiveCommand(t.Context(), newHostMessages(), isolatedRuntimeDir(t), socket, argv)
		done <- err
	}()
	return done
}

func (r escalationRig) refusalWithoutAQuestion(t *testing.T, argv ...string) error {
	t.Helper()
	done := r.dispatchAsync(t, argv)
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		for _, pending := range pendingApprovals(r.approvals) {
			settleApproval(r.approvals, pending.ID, approvalAnswer{scope: scopeDeny})
		}
		t.Fatalf("%v did not come back within 5s: the operator was asked", argv)
		return nil
	}
}

func (r escalationRig) dispatch(t *testing.T, argv ...string) (string, error) {
	t.Helper()
	out, _, err := dispatchLiveCommand(t.Context(), newHostMessages(), isolatedRuntimeDir(t), r.socket, argv)
	return out, err
}

func TestAVerbTheAgentMayNotRunIsPutToTheOperatorAndRunsOnAllow(t *testing.T) {
	rig := newEscalationRig(t)
	done := rig.dispatchAsync(t, []string{"probe", "verb", "--rule", "allow Read(*)"})

	pending := onlyPending(t, rig.approvals)
	if pending.Session != "s1" || pending.Tool != approval.VerbTool || !strings.Contains(pending.Subject, "probe verb") || !strings.Contains(pending.Subject, "allow Read(*)") {
		t.Fatalf("pending = %+v, want the verb asked as Herrscher(probe verb --rule \"allow Read(*)\") for s1", pending)
	}
	if !answerApproval(rig.approvals, pending.ID, approval.Allow) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err != nil {
		t.Fatalf("the allowed verb failed: %v", err)
	}
}

func TestAVerbTheOperatorRefusesNeverRuns(t *testing.T) {
	rig := newEscalationRig(t)
	done := rig.dispatchAsync(t, []string{"probe", "verb", "--rule", "allow Bash(*)"})

	pending := onlyPending(t, rig.approvals)
	if !answerApproval(rig.approvals, pending.ID, approval.Deny) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err == nil {
		t.Fatal("a refused verb must come back as an error")
	}
	if got := rig.store.ApprovalRules(); len(got) != 0 {
		t.Fatalf("rules = %v, want none after a refusal", got)
	}
}

func TestAnsweringAnApprovalIsRefusedWithoutAQuestion(t *testing.T) {
	rig := newEscalationRig(t)
	err := <-rig.dispatchAsync(t, []string{"approve", "allow", "abc"})
	if err == nil {
		t.Fatal("a session must not answer an approval")
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("pending = %+v, want no question: a session cannot ask to answer its own", pending)
	}
}

func TestASessionPickIsRefusedBeforeEscalation(t *testing.T) {
	cases := []struct {
		name    string
		request approval.Request
	}{
		{name: "a request about herrscher's roles", request: approval.Request{Tool: "Bash", Subject: "herrscher role grant --principal chat:9 --role owner"}},
		{name: "a request addressed to another person", request: approval.Request{Tool: "Bash", Subject: "git push", Person: "person-chat:2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rig := newEscalationRig(t)
			go askApproval(t.Context(), rig.approvals, rig.sessions, "s2", tc.request,
				approval.Policy{{Decision: approval.Ask, Tool: "Bash", Pattern: "*"}}, approval.ModeAsk, time.Minute, 0)
			asked := onlyPending(t, rig.approvals)

			done := rig.dispatchAsync(t, []string{nsSession, "pick", "--name", "s1", "--value", approvalPickPrefix + asked.ID + ":allow"})
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("a session picked an answer it may not give")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the pick went to the operator as an escalation instead of being refused first")
			}
			if pending := pendingApprovals(rig.approvals); len(pending) != 1 || pending[0].ID != asked.ID {
				t.Fatalf("pending = %+v, want only the original question: the refused pick must not ask the operator", pending)
			}
		})
	}
}

func TestAnAllowedVerbIsAnnouncedToTheSession(t *testing.T) {
	rig := newEscalationRig(t)
	done := rig.dispatchAsync(t, []string{"env", "set", "--key", "HERRSCHER_BACKEND", "--value", "cedar"})
	pending := onlyPending(t, rig.approvals)
	if !answerApproval(rig.approvals, pending.ID, approval.Allow) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err != nil {
		t.Fatalf("the allowed verb failed: %v", err)
	}
	notices := rig.events.all()
	if len(notices) != 1 || !strings.HasPrefix(notices[0], "s1: ") || !strings.Contains(notices[0], "env set") || !strings.Contains(notices[0], "allowed by the operator") {
		t.Fatalf("notices = %q, want one telling s1 the operator allowed env set", notices)
	}
	raw, err := os.ReadFile(rig.envFile)
	if err != nil || !strings.Contains(string(raw), "HERRSCHER_BACKEND=cedar") || !strings.Contains(string(raw), "# kept") {
		t.Fatalf("env file = %q, %v, want the new value and the comment kept", raw, err)
	}
}

func TestASecretIsRefusedBeforeTheOperatorIsAskedAndHiddenOnRead(t *testing.T) {
	rig := newEscalationRig(t)
	if err := rig.refusalWithoutAQuestion(t, "env", "set", "--key", "GATEWAY_BOT_TOKEN", "--value", "leaked"); err == nil || !strings.Contains(err.Error(), "never writes a secret") {
		t.Fatalf("setting a secret from a session: %v, want the refusal", err)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("pending = %+v: the secret must never reach a question", pending)
	}
	out, err := rig.dispatch(t, "env", "get")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "s3cret") || !strings.Contains(out, "GATEWAY_BOT_TOKEN=(set, hidden)") || !strings.Contains(out, "HERRSCHER_BACKEND=banyan") {
		t.Fatalf("env get = %q, want the secret hidden and the rest shown", out)
	}
}

func TestApproveListShowsASessionOnlyItsOwnQuestions(t *testing.T) {
	rig := newEscalationRig(t)
	other := make(chan approval.Decision, 1)
	go func() {
		decision, _ := askApproval(t.Context(), rig.approvals, rig.sessions, "s2", approval.Request{Tool: "Bash", Subject: "git push"},
			approval.Policy{{Decision: approval.Ask, Tool: "Bash", Pattern: "git push*"}}, approval.ModeAsk, time.Minute, 0)
		other <- decision
	}()
	onlyPending(t, rig.approvals)
	out, err := rig.dispatch(t, "approve", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "s2") || strings.Contains(out, "git push") {
		t.Fatalf("approve list from s1 = %q, want nothing of s2's question", out)
	}
	pending := pendingApprovals(rig.approvals)
	if !answerApproval(rig.approvals, pending[0].ID, approval.Deny) {
		t.Fatal("s2's question vanished")
	}
	<-other
}

func TestAClientThatHangsUpWithdrawsItsQuestion(t *testing.T) {
	rig := newEscalationRig(t)
	ctx, hangUp := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, _, err := dispatchLiveCommand(ctx, newHostMessages(), isolatedRuntimeDir(t), rig.socket, []string{"probe", "verb", "--rule", "allow Read(*)"})
		done <- err
	}()
	onlyPending(t, rig.approvals)
	hangUp()
	if err := <-done; err == nil {
		t.Fatal("a call withdrawn by its client reported success")
	}
	if !holdsWithin(t, pollEvery(t, 10*time.Millisecond), 5*time.Second, func() bool {
		return len(pendingApprovals(rig.approvals)) == 0
	}) {
		t.Fatalf("pending = %+v: the question outlived the call that asked it", pendingApprovals(rig.approvals))
	}
	if got := rig.store.ApprovalRules(); len(got) != 0 {
		t.Fatalf("rules = %v, want none: the call was withdrawn", got)
	}
}

func TestASessionAsksTheOperatorForASecretWithoutSendingIt(t *testing.T) {
	rig := newEscalationRig(t)
	out, err := rig.dispatch(t, "env", "request", "--key", "GATEWAY_BOT_TOKEN", "--reason", "the gateway needs it")
	if err != nil {
		t.Fatalf("env request: %v", err)
	}
	notices := rig.events.all()
	if len(notices) != 1 || !strings.Contains(notices[0], "GATEWAY_BOT_TOKEN") || !strings.Contains(notices[0], "herrscher env set") {
		t.Fatalf("notices = %q, out = %q, want one asking the operator to set the key", notices, out)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("pending = %+v, want no question: a request carries no value", pending)
	}
}

func TestADirectWriteIsAnnouncedAndAReadIsNot(t *testing.T) {
	rig := newEscalationRig(t)
	if _, err := rig.dispatch(t, "session", "send", "--name", "s1", "--text", "hello"); err != nil {
		t.Fatalf("session send: %v", err)
	}
	if _, err := rig.dispatch(t, "approve", "list"); err != nil {
		t.Fatalf("approve list: %v", err)
	}
	notices := rig.events.all()
	if len(notices) != 1 || !strings.Contains(notices[0], "session send") {
		t.Fatalf("notices = %q, want the send announced and the read left silent", notices)
	}
}

func TestASessionListsItsOwnRulesWithoutAQuestionOrANotice(t *testing.T) {
	rig := newEscalationRig(t)
	if _, err := rig.store.AddSessionApprovalRule("s1", "allow Read(*)"); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.store.AddSessionApprovalRule("s2", "allow Bash(*)"); err != nil {
		t.Fatal(err)
	}
	out, err := rig.dispatch(t, "approve", "rules")
	if err != nil {
		t.Fatalf("approve rules: %v", err)
	}
	if !strings.Contains(out, "Read(*)") || strings.Contains(out, "Bash(*)") {
		t.Fatalf("listing = %q, want s1's rule and nothing of s2", out)
	}
	if err := rig.refusalWithoutAQuestion(t, "approve", "rules", "--session", "s2"); err == nil {
		t.Fatal("s1 listed the rules of s2, outside its subtree")
	}
	if err := rig.refusalWithoutAQuestion(t, "approve", "rules", "s2"); err == nil {
		t.Fatal("s1 listed the rules of s2 named as an argument, outside its subtree")
	}
	if err := rig.refusalWithoutAQuestion(t, "approve", "rule"); err == nil || !strings.Contains(err.Error(), "approve rules") {
		t.Fatalf("bare approve rule = %v, want a refusal naming approve rules before any question", err)
	}
	if pending, notices := pendingApprovals(rig.approvals), rig.events.all(); len(pending) != 0 || len(notices) != 0 {
		t.Fatalf("pending = %+v, notices = %q, want a silent read", pending, notices)
	}
}

func TestASessionNeverUnsetsASecret(t *testing.T) {
	rig := newEscalationRig(t)
	if err := rig.refusalWithoutAQuestion(t, "env", "unset", "--key", "GATEWAY_BOT_TOKEN"); err == nil {
		t.Fatal("a session unset a secret")
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("pending = %+v, want the refusal before any question", pending)
	}
}

func TestASecretValueNeverReachesTheStreamOnItsWayToTheOperator(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer closeRead(client)
	es.add(server)

	rig := newEscalationRigOn(t, es.Publish)
	done := rig.dispatchAsync(t, []string{"config", "set", "--key", "mail.password", "--value", "hunter2"})
	pending := onlyPending(t, rig.approvals)

	opened := readStreamedEvents(t, client, 2)
	for _, event := range opened {
		if strings.Contains(event.Text, "hunter2") {
			t.Fatalf("the event stream carries the secret: %+v", event)
		}
	}
	if opened[1].T != eventwire.EventApprovalSubject || opened[1].Text != "Herrscher(config set --key mail.password --value …)" {
		t.Fatalf("subject event = %+v, want the displayed subject of %s", opened[1], pending.ID)
	}
	if !answerApproval(rig.approvals, pending.ID, approval.Deny) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err == nil {
		t.Fatal("a refused verb must come back as an error")
	}
}

func TestAnEscalatedVerbNoticeCarriesItsVerbAndNoArguments(t *testing.T) {
	rig := newEscalationRig(t)
	done := rig.dispatchAsync(t, []string{"probe", "verb", "--rule", "allow Bash(marker-alex)"})
	pending := onlyPending(t, rig.approvals)
	if !answerApproval(rig.approvals, pending.ID, approval.Deny) {
		t.Fatal("the question vanished before the operator answered")
	}
	if err := <-done; err == nil {
		t.Fatal("a refused verb must come back as an error")
	}
	notices := rig.events.all()
	if len(notices) == 0 {
		t.Fatal("no notice of the refused verb reached the session")
	}
	for _, notice := range notices {
		if strings.Contains(notice, "marker-alex") {
			t.Fatalf("the notice to the session carries the arguments of the verb: %q", notice)
		}
	}
	if !slices.ContainsFunc(notices, func(notice string) bool { return strings.Contains(notice, "probe verb") }) {
		t.Fatalf("the notice does not name the verb: %q", notices)
	}
}

func TestASessionsModeIsRefusedWithoutAQuestion(t *testing.T) {
	rig := newEscalationRig(t)
	done := rig.dispatchAsync(t, []string{"approve", "mode", "--session", "s1", "--mode", "strict"})
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("an agent's mode change was applied, want a refusal")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the agent's mode change waited for an answer, want a refusal without a question")
	}
	if waiting := pendingApprovals(rig.approvals); len(waiting) != 0 {
		t.Fatalf("the refused mode change left %d questions pending, want none", len(waiting))
	}
}

func mountProbeVerb(t *testing.T, reg *cli.Registry) {
	t.Helper()
	var failures []error
	run := func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("ran"), nil
	}
	leaf := contracts.Leaf(cli.TreeName("verb", &failures), contracts.EffectWrite, run).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAsks).Access(approveResource).ValueParam("rule", "the rule", false)
	if err := mountNative(reg, contracts.Family(cli.TreeName("probe", &failures), contracts.RoleOperator, leaf)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
}

func TestASessionAllowRemembersTheVerbForTheNextCall(t *testing.T) {
	rig := newEscalationRigOn(t, func(string, contracts.Event) {})
	argv := []string{"probe", "verb", "--rule", "allow Read(*)"}
	done := rig.dispatchAsync(t, argv)

	pending := onlyPending(t, rig.approvals)
	request, found := rig.approvals.requestOf(pending.ID)
	if !found {
		t.Fatal("the pending question has no request to remember")
	}
	if _, err := rig.hub.reg.Dispatch(WithLocalOperator(t.Context()), []string{"approve", "allow", pending.ID, "--session", "s1"}); err != nil {
		t.Fatalf("approve allow --session s1: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("the allowed verb failed: %v", err)
	}
	if !rig.sessions.remembers("s1", request) {
		t.Fatal("an allow in the session scope did not remember the verb for s1")
	}

	again := rig.dispatchAsync(t, argv)
	select {
	case err := <-again:
		if err != nil {
			t.Fatalf("the remembered verb was refused on its next call: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the remembered verb asked again instead of running on its next call")
	}
	if waiting := pendingApprovals(rig.approvals); len(waiting) != 0 {
		t.Fatalf("the next call left %d questions pending, want none", len(waiting))
	}

	other := rig.dispatchAsyncFrom(t, rig.socketS2, argv)
	asked := onlyPending(t, rig.approvals)
	if asked.Session != "s2" {
		t.Fatalf("the question went to %q, want s2 to be asked for the same verb after an allow in s1's scope", asked.Session)
	}
	if !answerApproval(rig.approvals, asked.ID, approval.Deny) {
		t.Fatal("the question for s2 vanished before the operator answered")
	}
	if err := <-other; err == nil {
		t.Fatal("the verb denied for s2 must come back as an error")
	}
}
