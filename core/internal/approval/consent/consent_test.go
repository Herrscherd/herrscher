package consent

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

func TestARuleDecidesWithoutAPerson(t *testing.T) {
	if decision, reason := openCounter(ruling(approval.Allow, "Bash", "git push*")).Decide(t.Context(), "s1", push()); decision != approval.Allow || reason != "" {
		t.Errorf("an allow rule = %v, %q", decision, reason)
	}
	decision, reason := openCounter(ruling(approval.Deny, "Bash", "git push*")).Decide(t.Context(), "s1", push())
	if decision != approval.Deny || !strings.Contains(reason, pushText) {
		t.Errorf("a deny rule = %v, %q, want a refusal that names the call", decision, reason)
	}
}

func TestACallIsPutToThePersonOfTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		counter := openCounter(asking())
		reasons := make(chan string, 1)
		go func() {
			_, reason := counter.Decide(t.Context(), "s1", push())
			reasons <- reason
		}()
		waiting := counter.answeredWith(t, approvaldesk.Answer{Scope: approvaldesk.Refused, Reason: "not today"})
		if waiting.Session != "s1" || waiting.Request.Person != "sam" {
			t.Errorf("the request goes to %q for %q, want sam for s1", waiting.Request.Person, waiting.Session)
		}
		if reason := <-reasons; !strings.Contains(reason, "not today") {
			t.Errorf("the refusal %q lost the words of the person", reason)
		}
	})
}

func TestACallerThatCannotWaitIsAnsweredAtItsBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		counter := openCounter(asking())
		started := time.Now()
		decision, reason := counter.DecideWithin(t.Context(), time.Minute, "s1", push())
		if decision != approval.Deny || reason == "" {
			t.Errorf("an unanswered call = %v, %q, want a refusal with its reason", decision, reason)
		}
		if waited := time.Since(started); waited != time.Minute {
			t.Errorf("the caller waited %v, want its bound", waited)
		}
		if left := counter.desk.Waiting(); len(left) != 0 {
			t.Errorf("%d requests still wait after the bound", len(left))
		}
	})
}

func TestTheModeOfTheSessionDoesNotCountForAVerb(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		counter := openCounter(Posture{Mode: approval.ModeBypass, Wait: time.Hour})
		if decision, _ := counter.Decide(t.Context(), "s1", push()); decision != approval.Allow {
			t.Fatalf("a call in bypass = %v, want it allowed", decision)
		}
		decided := make(chan approval.Decision, 1)
		go func() {
			decision, _ := counter.DecideVerb(t.Context(), "s1", approval.Request{Tool: approval.VerbTool, Subject: "session create"})
			decided <- decision
		}()
		counter.answeredWith(t, approvaldesk.Answer{Scope: approvaldesk.Once})
		if decision := <-decided; decision != approval.Allow {
			t.Errorf("the verb = %v after its person allowed it", decision)
		}
	})
}

func TestATrackedFileFollowsItsRule(t *testing.T) {
	for _, tt := range []struct {
		name    string
		posture Posture
		ask     bool
		want    bool
	}{
		{name: "allowed", posture: ruling(approval.Allow, approval.VerbTool, "mcp write .mcp.json"), ask: true, want: true},
		{name: "allowed without asking", posture: ruling(approval.Allow, approval.VerbTool, "mcp write .mcp.json"), want: true},
		{name: "denied", posture: ruling(approval.Deny, approval.VerbTool, "mcp write .mcp.json"), ask: true},
		{name: "denied without asking", posture: ruling(approval.Deny, approval.VerbTool, "mcp write .mcp.json")},
		{name: "to ask, without asking", posture: asking()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			counter := openCounter(tt.posture)
			if got := counter.AllowsTracked(t.Context(), "s1", ".mcp.json", tt.ask); got != tt.want {
				t.Errorf("AllowsTracked = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestATrackedFileWithoutARuleIsPutToAPerson(t *testing.T) {
	for _, scope := range []approvaldesk.Scope{approvaldesk.Once, approvaldesk.Refused} {
		synctest.Test(t, func(t *testing.T) {
			counter := openCounter(asking())
			allowed := make(chan bool, 1)
			go func() { allowed <- counter.AllowsTracked(t.Context(), "s1", "agents/mcp.json", true) }()
			if waiting := counter.answeredWith(t, approvaldesk.Answer{Scope: scope}); waiting.Request.Shown != "mcp write agents/mcp.json" {
				t.Errorf("the person reads %q", waiting.Request.Shown)
			}
			if got := <-allowed; got != (scope == approvaldesk.Once) {
				t.Errorf("AllowsTracked = %v after %v", got, scope)
			}
		})
	}
}

func TestABackendGetsTheAnswerToItsOwnRequest(t *testing.T) {
	asked := contracts.ApprovalRequest{ID: "req-1", Tool: " Bash ", Subject: "git push"}
	allowed := openCounter(ruling(approval.Allow, "Bash", "git push*")).Asker("s1", BridgeBound)(t.Context(), asked)
	if allowed.ID != asked.ID || allowed.Decision != contracts.DecisionAllow || allowed.Reason != "" {
		t.Errorf("the answer = %+v, want req-1 allowed", allowed)
	}
	denied := openCounter(ruling(approval.Deny, "Bash", "git push*")).Asker("s1", BridgeBound)(t.Context(), asked)
	if denied.ID != asked.ID || denied.Decision != contracts.DecisionDeny || !strings.Contains(denied.Reason, pushText) {
		t.Errorf("the answer = %+v, want req-1 denied with its reason", denied)
	}
}
