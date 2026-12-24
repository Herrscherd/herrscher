package host

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

const bearerCommand = "curl -H 'Authorization: Bearer hunter2' https://x.example"

func TestBashSecretNeverReachesTheStreamOrApproveList(t *testing.T) {
	req := approval.Request{Tool: "Bash", Subject: bearerCommand}
	if got := streamSubject(req); strings.Contains(got, "hunter2") || !strings.Contains(got, "Bearer …") {
		t.Fatalf("streamSubject = %q, want the bearer value masked", got)
	}
	approvals := testApprovals(t)
	askAndWait(t, approvals, "s1", req)
	pending := listedApprovals(WithLocalOperator(t.Context()), t, pendingList(t, approvals, newSessionTable(clitext.NewMessages(), nil, nil)))
	if len(pending) != 1 {
		t.Fatalf("approve list = %d entries, want 1", len(pending))
	}
	if strings.Contains(pending[0].Subject, "hunter2") || !strings.Contains(pending[0].Subject, "Bearer …") {
		t.Fatalf("approve list subject = %q, want the bearer value masked", pending[0].Subject)
	}
}

func TestBashSecretNeverReachesTheRiskJudge(t *testing.T) {
	req := approval.Request{Tool: "Bash", Subject: bearerCommand}
	prompt := riskPrompt(req)
	if strings.Contains(prompt, "hunter2") {
		t.Fatalf("the risk prompt carries the value: %q", prompt)
	}
	if !strings.Contains(prompt, "Bearer …") {
		t.Fatalf("the risk prompt does not carry the masked subject: %q", prompt)
	}
}

func TestBashSecretStaysRawForTheChat(t *testing.T) {
	req := approval.Request{Tool: "Bash", Subject: bearerCommand}
	if got := describeRequest(req); !strings.Contains(got, "hunter2") {
		t.Fatalf("the chat subject = %q, want the raw subject as before", got)
	}
}

func TestBashSecretIsNeverRuledAlways(t *testing.T) {
	req := approval.Request{Tool: "Bash", Subject: bearerCommand}
	if !hidesSubject(req) {
		t.Fatal("a command whose displayed form differs must not be ruled always")
	}
	var warn bytes.Buffer
	allowAlways(t, testApprovals(t, reportedTo(testLanguage(), &warn)), req)
	if strings.Contains(warn.String(), "hunter2") {
		t.Fatalf("the warning carries the value: %q", warn.String())
	}
	if warn.Len() == 0 {
		t.Fatal("the always rule was refused without a warning")
	}
}

func TestBashWithoutSecretCanBeRuledAlways(t *testing.T) {
	req := approval.Request{Tool: "Bash", Subject: "go test ./..."}
	if hidesSubject(req) {
		t.Fatal("a command without secret must stay rulable always")
	}
	if got := displayedSubject(req); got != "go test ./..." {
		t.Fatalf("displayedSubject = %q, want the command byte for byte", got)
	}
}

func TestVerbCommandSecretIsMaskedButReadable(t *testing.T) {
	h := redactionHub(t)
	got := shownFor(t, h, "agent", "create", "--name", "a1", "--cmd", "banyan --token hunter2")
	if strings.Contains(got, "hunter2") {
		t.Fatalf("the displayed subject carries the value: %q", got)
	}
	if !strings.Contains(got, "--token …") {
		t.Fatalf("the displayed subject = %q, want the option name kept", got)
	}
	req := secretVerbRequest(t, "agent", "create", "--name", "a1", "--cmd", "banyan --token hunter2")
	if !hidesSubject(req) {
		t.Fatal("a verb whose command displays masked must not be ruled always")
	}
}

func TestSessionShellCommandSecretIsMaskedButReadable(t *testing.T) {
	h := redactionHub(t)
	got := shownFor(t, h, "session", "shell", "--name", "s1", "--cmd", bearerCommand)
	if strings.Contains(got, "hunter2") {
		t.Fatalf("the displayed subject carries the value: %q", got)
	}
	if !strings.Contains(got, "Bearer …") {
		t.Fatalf("the displayed subject = %q, want the header name kept", got)
	}
}

func TestApproveAskSubjectSecretIsMaskedButReadable(t *testing.T) {
	h := redactionHub(t)
	got := shownFor(t, h, "approve", "ask", "--session", "s1", "--tool", "Bash", "--subject", bearerCommand)
	if strings.Contains(got, "hunter2") {
		t.Fatalf("approve ask subject leaked the secret: %q", got)
	}
	if !strings.Contains(got, "Bearer …") {
		t.Fatalf("approve ask subject = %q, want the command kept readable", got)
	}
}
