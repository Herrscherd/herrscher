package approvalview

import (
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

const (
	secret        = "hunter2"
	bearerCommand = "curl -H 'Authorization: Bearer " + secret + "' https://x.example"
)

func bearerRequest() approval.Request {
	return approval.Request{Tool: "Bash", Subject: bearerCommand}
}

func maskedVerb() approval.Request {
	return approval.Request{
		Tool:    approval.VerbTool,
		Subject: "env set --key API_HOST --value " + secret,
		Shown:   "env set --key API_HOST --value …",
	}
}

func TestOnlyAnswerersReadTheSecretsOfASubject(t *testing.T) {
	for _, tt := range []struct {
		name    string
		request approval.Request
		masked  string
	}{
		{name: "a command", request: bearerRequest(), masked: "Bearer …"},
		{name: "a verb of the daemon", request: maskedVerb(), masked: "--value …"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !Hides(tt.request) {
				t.Error("the request is not said to hide a part of its subject")
			}
			for place, text := range map[string]string{"stream": streamed(tt.request), "warning": Masked(tt.request), "subject": Subject(tt.request)} {
				if strings.Contains(text, secret) || !strings.Contains(text, tt.masked) {
					t.Errorf("the %s = %q, want the value masked and the rest readable", place, text)
				}
			}
			if text := Describe(tt.request); !strings.Contains(text, secret) {
				t.Errorf("the answerers read %q, want the subject as it was asked", text)
			}
		})
	}
}

func TestASubjectWithoutSecretIsShownAsWritten(t *testing.T) {
	request := approval.Request{Tool: "Bash", Subject: "go test ./..."}
	if Hides(request) {
		t.Error("the request is said to hide a part of its subject")
	}
	if got := Subject(request); got != request.Subject {
		t.Errorf("Subject = %q, want %q", got, request.Subject)
	}
}

func TestTheStreamShowsOnlyTheDisplayedSubject(t *testing.T) {
	for _, tt := range []struct {
		name    string
		request approval.Request
		want    string
	}{
		{name: "a verb shows its displayed form", request: approval.Request{Tool: approval.VerbTool, Subject: "drive write notes/a.md", Shown: "drive write notes/a.md"}, want: "Herrscher(drive write notes/a.md)"},
		{name: "a verb without a displayed form is hidden", request: approval.Request{Tool: approval.VerbTool, Subject: "env set API_HOST hunter2"}, want: "Herrscher(…)"},
		{name: "a tool shows its subject", request: approval.Request{Tool: "Bash", Subject: "make test"}, want: "Bash(make test)"},
		{name: "a tool without subject shows its name", request: approval.Request{Tool: "Bash"}, want: "Bash"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := streamed(tt.request); got != tt.want {
				t.Fatalf("streamed = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTheStreamedSubjectIsBoundedWhateverTheTool(t *testing.T) {
	long := strings.Repeat("x", 3*clitext.ExcerptRunes)
	for _, request := range []approval.Request{
		{Tool: "Bash", Subject: long},
		{Tool: approval.VerbTool, Subject: long, Shown: long},
	} {
		if got := []rune(streamed(request)); len(got) > clitext.ExcerptRunes+1 {
			t.Fatalf("the subject streamed for %s has %d runes, want at most %d", request.Tool, len(got), clitext.ExcerptRunes+1)
		}
	}
}

func TestARequestIsAnnouncedWithItsDeadlineItsRiskAndItsSubject(t *testing.T) {
	deadline := time.Date(2026, time.March, 4, 5, 6, 7, 890, time.UTC)
	asked := Asked{ID: "a1", Request: maskedVerb(), Deadline: deadline}
	due := contracts.Event{T: eventwire.EventApproval, Value: "a1", Text: "2026-03-04T05:06:07Z"}
	masked := contracts.Event{T: eventwire.EventApprovalSubject, Value: "a1", Text: "Herrscher(env set --key API_HOST --value …)"}
	whole := contracts.Event{T: eventwire.EventApprovalSubject, Value: "a1", Text: "Herrscher(env set --key API_HOST --value hunter2)"}
	assertEvents(t, "stream", asked.StreamEvents(), due, masked)
	assertEvents(t, "answerers", asked.AnswererEvents(), due, whole)

	asked.Risk = new(approval.RiskHigh)
	assertEvents(t, "rated", asked.StreamEvents(), due, contracts.Event{T: eventwire.EventApprovalRisk, Value: "a1", Text: approval.RiskHigh.String()}, masked)
}

func assertEvents(t *testing.T, who string, got []contracts.Event, want ...contracts.Event) {
	t.Helper()
	same := func(left, right contracts.Event) bool {
		return left.T == right.T && left.Value == right.Value && left.Text == right.Text
	}
	if !slices.EqualFunc(got, want, same) {
		t.Errorf("%s: events = %+v, want %+v", who, got, want)
	}
}

func TestAClosedRequestTellsHowItEnded(t *testing.T) {
	for outcome, want := range map[approvaldesk.Outcome]string{
		approvaldesk.Allowed: protocol.ApprovalOutcomeAllow,
		approvaldesk.Denied:  protocol.ApprovalOutcomeDeny,
		approvaldesk.Expired: protocol.ApprovalOutcomeExpired,
		approvaldesk.Ended:   protocol.ApprovalOutcomeEnded,
	} {
		assertEvents(t, want, []contracts.Event{ClosedEvent("a1", outcome)}, contracts.Event{T: eventwire.EventApprovalAnswered, Value: "a1", Text: want})
	}
}
