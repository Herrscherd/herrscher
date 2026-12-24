package host

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
	approvals := newApprovalTableWithNoMountedLeaf(&warn).withRules(rules)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	out := askInBackground(approvals, sessions, "s1", envSecretRequest(t), askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	if handled, err := answerApprovalPick(approvals, "s1", approvalPickPrefix+pending.ID+":allow-always"); err != nil || !handled {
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

func TestAlwaysOnACloneURLWithCredentialsWritesNoRule(t *testing.T) {
	var warn bytes.Buffer
	rules := &recordingRules{}
	approvals := newApprovalTableWithNoMountedLeaf(&warn).withRules(rules)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	req := secretVerbRequest(t, "session", "create", "--name", "s2", "--clone", "https://u:hunter2@example.com/o/r.git")
	approvals.remember(sessions, &pendingApproval{id: "p1", session: "s1", req: req}, scopeAlways)
	if len(rules.rules) != 0 {
		t.Fatalf("rules written %q, want none", rules.rules)
	}
	if strings.Contains(warn.String(), "hunter2") {
		t.Fatalf("warning %q carries the secret", warn.String())
	}
	if !strings.Contains(warn.String(), "https://example.com/o/r.git") {
		t.Fatalf("warning %q does not name the clone by its host and path", warn.String())
	}
}

func TestAlwaysOnAPlainSubjectWritesItsRule(t *testing.T) {
	rules := &recordingRules{}
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard).withRules(rules)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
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
		{name: "an always scope without a rule store", scope: scopeAlways, want: "shown masked"},
		{name: "an always scope with a rule store it never reaches", scope: scopeAlways, rules: &recordingRules{}, want: "shown masked"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var warn bytes.Buffer
			approvals := newApprovalTableWithNoMountedLeaf(&warn).withRules(tt.rules)
			sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
			approvals.remember(sessions, &pendingApproval{id: "p1", session: "s1", req: envSecretRequest(t)}, tt.scope)
			got := warn.String()
			if strings.Contains(got, "hunter2") {
				t.Fatalf("warning %q carries the secret", got)
			}
			if !strings.Contains(got, tt.want) {
				t.Fatalf("warning %q, want it to contain %q", got, tt.want)
			}
			if recorded, ok := tt.rules.(*recordingRules); ok && len(recorded.rules) != 0 {
				t.Fatalf("rules written %q, want none", recorded.rules)
			}
		})
	}
}

func TestTheAlwaysChoiceIsNotOfferedForAHiddenSubject(t *testing.T) {
	values := choiceValues(approvalChoices("p1", envSecretRequest(t)))
	if slices.Contains(values, approvalPickPrefix+"p1:"+scopeAlways.String()) {
		t.Fatalf("choices %q offer allow-always for a masked subject", values)
	}
	for _, want := range []approvalScope{scopeOnce, scopeSession, scopeDeny} {
		if !slices.Contains(values, approvalPickPrefix+"p1:"+want.String()) {
			t.Fatalf("choices %q lack %q", values, want.String())
		}
	}
	for _, choice := range approvalChoices("p1", envSecretRequest(t)) {
		if strings.Contains(choice.Label, "hunter2") {
			t.Fatalf("choice label %q carries the secret", choice.Label)
		}
	}
}

func TestTheAlwaysChoiceIsOfferedForAPlainSubject(t *testing.T) {
	req := approval.Request{Tool: "Bash", Subject: "go test ./..."}
	values := choiceValues(approvalChoices("p1", req))
	if !slices.Contains(values, approvalPickPrefix+"p1:"+scopeAlways.String()) {
		t.Fatalf("choices %q do not offer allow-always for a plain subject", values)
	}
}

func TestAlwaysOnAMaskedCommandAllowsOnceAndWarns(t *testing.T) {
	var warn bytes.Buffer
	rules := &recordingRules{}
	approvals := newApprovalTableWithNoMountedLeaf(&warn).withRules(rules)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	req := approval.Request{Tool: "Bash", Subject: "curl -H 'Authorization: Bearer hunter2' https://x.example"}
	approvals.remember(sessions, &pendingApproval{id: "p1", session: "s1", req: req}, scopeAlways)
	if len(rules.rules) != 0 {
		t.Fatalf("rules written %q, want none", rules.rules)
	}
	if strings.Contains(warn.String(), "hunter2") {
		t.Fatalf("warning %q carries the secret", warn.String())
	}
	if warn.Len() == 0 {
		t.Fatal("the always answer on a masked command was taken without a warning")
	}
}

func choiceValues(choices []contracts.Choice) []string {
	values := make([]string, 0, len(choices))
	for _, choice := range choices {
		values = append(values, choice.Value)
	}
	return values
}
