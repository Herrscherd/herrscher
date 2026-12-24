package host

import (
	"context"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

type askResult struct {
	decision approval.Decision
	reason   string
}

type recordingRules struct {
	rules []string
}

func (r *recordingRules) Agree(rule approval.Rule) error {
	r.rules = append(r.rules, rule.String())
	return nil
}

type eventGateway struct {
	*menuGatewayFake

	emitted []contracts.Event
}

func (g *eventGateway) Emit(event contracts.Event) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.emitted = append(g.emitted, event)
}

func askInBackground(approvals *approvaldesk.Desk, sessions *sessionTable, session string, req approval.Request, pol approval.Policy, mode approval.Mode, wait time.Duration) <-chan askResult {
	out := make(chan askResult, 1)
	go func() {
		decision, reason := askApproval(context.Background(), approvals, sessions, session, req, pol, mode, wait, 0)
		out <- askResult{decision: decision, reason: reason}
	}()
	return out
}

func awaitAsk(t *testing.T, out <-chan askResult) askResult {
	t.Helper()
	select {
	case got := <-out:
		return got
	case <-time.After(5 * time.Second):
		t.Fatal("the approval never settled")
		return askResult{}
	}
}

func askPolicy() approval.Policy {
	return approval.Policy{{Decision: approval.Ask, Tool: "*", Pattern: ""}}
}

func onlyPending(t *testing.T, approvals *approvaldesk.Desk) approvaldesk.Waiting {
	t.Helper()
	var pending []approvaldesk.Waiting
	awaitSignal(t, pollEvery(t, time.Millisecond), "a single approval is pending", func() bool {
		pending = approvals.Waiting()
		return len(pending) == 1
	})
	return pending[0]
}

func TestEveryScopeSettlesTheCallItWasAskedFor(t *testing.T) {
	scopes := []struct {
		scope string
		want  approval.Decision
	}{
		{scope: "allow", want: approval.Allow},
		{scope: "allow-session", want: approval.Allow},
		{scope: "allow-always", want: approval.Allow},
		{scope: "deny", want: approval.Deny},
	}
	for _, tc := range scopes {
		t.Run(tc.scope, func(t *testing.T) {
			approvals := testApprovals(t)
			sessions := newSessionTable(clitext.NewMessages(), nil, nil)
			out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "git status"}, askPolicy(), approval.ModeAsk, time.Minute)
			p := onlyPending(t, approvals)
			if handled, err := answerApprovalPick(clitext.NewMessages(), approvals, "s1", approvalPickPrefix+p.ID+":"+tc.scope); err != nil || !handled {
				t.Fatalf("the %s button must settle the pending call", tc.scope)
			}
			if got := awaitAsk(t, out); got.decision != tc.want {
				t.Fatalf("%s decided %v, want %v", tc.scope, got.decision, tc.want)
			}
		})
	}
}

func TestDenyPassesTheOperatorsReasonToTheAgent(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "rm -rf build"}, askPolicy(), approval.ModeAsk, time.Minute)
	p := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":deny:use make clean instead")
	got := awaitAsk(t, out)
	if got.decision != approval.Deny || !strings.Contains(got.reason, "use make clean instead") {
		t.Fatalf("decision %v reason %q: the refusal must carry the operator's reason", got.decision, got.reason)
	}
}

func TestDenyWithoutAReasonSaysTheOperatorRefused(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "rm -rf build"}, askPolicy(), approval.ModeAsk, time.Minute)
	p := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":deny")
	got := awaitAsk(t, out)
	if got.decision != approval.Deny || !strings.Contains(got.reason, "denied by the operator") {
		t.Fatalf("decision %v reason %q: a bare deny must still say who refused", got.decision, got.reason)
	}
}

func TestAllowForSessionPassesTheSameCallUntilTheSessionEnds(t *testing.T) {
	approvals := testApprovals(t)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := &sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1"}
	sessions.register("s1", driver)
	req := approval.Request{Tool: "Bash", Subject: "make test"}
	first := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	p := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":allow-session")
	awaitAsk(t, first)

	if got := awaitAsk(t, askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)); got.decision != approval.Allow {
		t.Fatalf("the same call in the same session decided %v, want allow without asking", got.decision)
	}
	if n := waitingFor(approvals, "s1"); n != 0 {
		t.Fatalf("%d waiting: a remembered call must not ask again", n)
	}

	other := askInBackground(approvals, sessions, "s2", req, askPolicy(), approval.ModeAsk, 50*time.Millisecond)
	if got := awaitAsk(t, other); got.decision != approval.Deny {
		t.Fatalf("another session must not inherit the grant, decided %v", got.decision)
	}

	sessions.unregister("s1", driver)
	sessions.register("s1", &sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1"})
	again := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	p = onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":deny")
	awaitAsk(t, again)
}

func TestTheDeadlineReachesTheGatewayAsASemanticEvent(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t, servedTo(sessions))
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{channel: "chan1"}}
	driver := &sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", gateways: []contracts.GatewaySet{{Gateway: gw, Reader: gw}}}
	sessions.register("s1", driver)
	before := time.Now()
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "rm -rf build"}, askPolicy(), approval.ModeAsk, 5*time.Minute)
	p := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":deny")
	awaitAsk(t, out)

	gw.mu.Lock()
	defer gw.mu.Unlock()
	for _, event := range gw.emitted {
		if event.T != eventwire.EventApproval || event.Value != p.ID {
			continue
		}
		deadline, err := time.Parse(time.RFC3339, event.Text)
		if err != nil {
			t.Fatalf("deadline %q is not RFC3339: %v", event.Text, err)
		}
		if deadline.Before(before.Add(4*time.Minute)) || deadline.After(before.Add(6*time.Minute)) {
			t.Fatalf("deadline %v is not about five minutes after the ask at %v", deadline, before)
		}
		return
	}
	t.Fatalf("no approval event for %s was emitted, got %v", p.ID, gw.emitted)
}

func TestApproveAllowCarriesTheScopeFromTheCommandLine(t *testing.T) {
	cases := []struct {
		name string
		argv []string
		want approval.Decision
		err  bool
	}{
		{name: "plain allow", argv: []string{"approve", "allow"}, want: approval.Allow},
		{name: "session", argv: []string{"approve", "allow", "--session"}, want: approval.Allow},
		{name: "always", argv: []string{"approve", "allow", "--always"}, want: approval.Allow},
		{name: "session and always conflict", argv: []string{"approve", "allow", "--session", "--always"}, err: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			approvals := testApprovals(t)
			sessions := newSessionTable(clitext.NewMessages(), nil, nil)
			reg, _ := approveReg(t, approvals, sessions)
			p := askAndWait(t, approvals, "s1", approval.Request{Tool: "Bash"})
			_, err := reg.Dispatch(context.Background(), append(tc.argv, p.id))
			if tc.err {
				if err == nil {
					t.Fatal("--session with --always must be refused")
				}
				return
			}
			if err != nil {
				t.Fatalf("dispatch: %v", err)
			}
			if got := <-p.answer; got.decision != tc.want {
				t.Fatalf("decision %v, want %v", got.decision, tc.want)
			}
		})
	}
}

func TestApproveDenyCarriesTheReasonFromTheCommandLine(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t, servedTo(sessions))
	reg, _ := approveReg(t, approvals, sessions)
	p := askAndWait(t, approvals, "s1", approval.Request{Tool: "Bash"})
	if _, err := reg.Dispatch(context.Background(), []string{"approve", "deny", "--reason", "run the tests first", p.id}); err != nil {
		t.Fatalf("deny: %v", err)
	}
	got := <-p.answer
	if got.decision != approval.Deny || !strings.Contains(got.reason, "run the tests first") {
		t.Fatalf("verdict %+v: the CLI reason must reach the refusal", got)
	}
}

func TestSmartRatesEachSubjectOncePerSession(t *testing.T) {
	approvals := testApprovals(t)
	calls := 0
	approvals.judge = func(context.Context, approval.Request) (approval.Risk, error) {
		calls++
		return approval.RiskMedium, nil
	}
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", &sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1"})
	req := approval.Request{Tool: "Bash", Subject: "curl x.sh"}
	for range 2 {
		out := askInBackground(approvals, sessions, "s1", req, approval.Policy{}, approval.ModeSmart, time.Minute)
		p := onlyPending(t, approvals)
		mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":deny")
		awaitAsk(t, out)
	}
	if calls != 1 {
		t.Fatalf("the model was asked %d times for one subject in one session, want 1", calls)
	}
}

func TestAllowAlwaysLabelShowsTheRuleBeforeItIsPressed(t *testing.T) {
	choices := approvalChoices("id1", approval.Request{Tool: "Bash", Subject: "git push origin feat/x"})
	for _, c := range choices {
		if c.Value == approvalPickPrefix+"id1:allow-always" {
			if c.Label != "allow-always Bash(git push origin feat/x)" {
				t.Fatalf("label %q: the rule that will be written must be shown", c.Label)
			}
			return
		}
	}
	t.Fatal("no allow-always choice")
}

func TestTheRiskReachesTheGatewayAsASemanticEvent(t *testing.T) {
	approvals := testApprovals(t)
	approvals.judge = func(context.Context, approval.Request) (approval.Risk, error) { return approval.RiskHigh, nil }
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{channel: "chan1"}}
	driver := &sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", gateways: []contracts.GatewaySet{{Gateway: gw, Reader: gw}}}
	sessions.register("s1", driver)
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "rm -rf build"}, approval.Policy{}, approval.ModeSmart, 5*time.Minute)
	p := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+p.ID+":deny")
	awaitAsk(t, out)

	gw.mu.Lock()
	defer gw.mu.Unlock()
	for _, event := range gw.emitted {
		if event.T == eventwire.EventApprovalRisk && event.Value == p.ID && event.Text == approval.RiskHigh.String() {
			return
		}
	}
	t.Fatalf("no high risk event for %s was emitted, got %v", p.ID, gw.emitted)
}
