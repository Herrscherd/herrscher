package host

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func envSecretRequest(t *testing.T) approval.Request {
	t.Helper()
	return secretVerbRequest(t, "env", "set", "--key", "K", "--value", "hunter2")
}

func TestAlwaysOnASecretAllowsOnceWithoutWritingARule(t *testing.T) {
	var warn bytes.Buffer
	rules := &recordingRules{}
	approvals := newApprovalTable(&warn).withRules(rules)
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	out := askInBackground(approvals, sessions, "s1", envSecretRequest(t), askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	if !answerApprovalPick(approvals, "s1", approvalPickPrefix+pending.ID+":allow-always") {
		t.Fatal("the operator's pick was not taken")
	}
	if got := awaitAsk(t, out); got.decision != approval.Allow {
		t.Fatalf("decision %q, want allow", got.decision)
	}
	if len(rules.rules) != 0 {
		t.Fatalf("rules written %q, want none", rules.rules)
	}
	if strings.Contains(warn.String(), "hunter2") {
		t.Fatalf("warning %q carries the secret", warn.String())
	}
	if !strings.Contains(warn.String(), "Herrscher(env set --key K --value …)") {
		t.Fatalf("warning %q does not name the request in its masked form", warn.String())
	}
}

func TestAlwaysOnAPlainSubjectWritesItsRule(t *testing.T) {
	rules := &recordingRules{}
	approvals := newApprovalTable(io.Discard).withRules(rules)
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	req := approval.Request{Tool: "Bash", Subject: "git push"}
	rule, ok := approval.RuleFor(req.Tool, req.Subject)
	if !ok {
		t.Fatal("the subject must have an exact rule")
	}
	approvals.remember(sessions, &pendingApproval{id: "p1", session: "s1", req: req}, scopeAlways)
	if want := []string{rule.String()}; !slices.Equal(rules.rules, want) {
		t.Fatalf("rules written %q, want %q", rules.rules, want)
	}
}

func TestNoWarningOnASecretRequestCarriesTheSecret(t *testing.T) {
	tests := []struct {
		name  string
		scope approvalScope
		rules approvalRules
		want  string
	}{
		{name: "a session scope without a driver", scope: scopeSession, want: `session "s1" is not running`},
		{name: "an always scope without a rule store", scope: scopeAlways, want: "holds a secret"},
		{name: "an always scope whose store refuses", scope: scopeAlways, rules: failingRules{}, want: "holds a secret"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var warn bytes.Buffer
			approvals := newApprovalTable(&warn).withRules(tt.rules)
			sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
			approvals.remember(sessions, &pendingApproval{id: "p1", session: "s1", req: envSecretRequest(t)}, tt.scope)
			got := warn.String()
			if strings.Contains(got, "hunter2") {
				t.Fatalf("warning %q carries the secret", got)
			}
			if !strings.Contains(got, tt.want) {
				t.Fatalf("warning %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func TestTheAlwaysChoiceOfASecretRequestNamesNoRule(t *testing.T) {
	req := envSecretRequest(t)
	if got, want := scopeLabel(scopeAlways, req), scopeAlways.String(); got != want {
		t.Fatalf("always label %q, want %q", got, want)
	}
	for _, choice := range approvalChoices("p1", req) {
		if strings.Contains(choice.Label, "hunter2") {
			t.Fatalf("choice label %q carries the secret", choice.Label)
		}
	}
}
