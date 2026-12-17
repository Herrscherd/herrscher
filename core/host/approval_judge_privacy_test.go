package host

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func secretVerbRequest(t *testing.T, args ...string) approval.Request {
	t.Helper()
	h := redactionHub(t)
	path, input, ok, err := h.reg.Index().Resolve(args)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("%v does not resolve to a command", args)
	}
	return approval.Request{
		Tool:    approval.VerbTool,
		Subject: h.callSubject(path, input, args),
		Shown:   h.displaySubject(path, input, h.callSubject(path, input, args)),
	}
}

func TestTheRiskPromptNeverCarriesASecretValue(t *testing.T) {
	tests := [][]string{
		{"env", "set", "--key", "K", "--value", "hunter2"},
		{"config", "set", "--key", "mail.password", "--value", "hunter2"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			req := secretVerbRequest(t, args...)
			prompt := riskPrompt(req)
			if strings.Contains(prompt, "hunter2") {
				t.Fatalf("the risk prompt carries the value: %q", prompt)
			}
			if !strings.Contains(prompt, "subject: "+req.Shown) {
				t.Fatalf("the risk prompt does not carry the displayed subject %q", req.Shown)
			}
		})
	}
}

func TestTheSmartWarningsNeverLogASecretValue(t *testing.T) {
	req := secretVerbRequest(t, "config", "set", "--key", "mail.password", "--value", "hunter2")
	tests := []struct {
		name  string
		judge riskJudge
	}{
		{name: "no model", judge: nil},
		{name: "model failure", judge: func(context.Context, approval.Request) (approval.Risk, error) {
			return 0, errors.New("backend unreachable")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var warn bytes.Buffer
			table := newApprovalTable(&warn)
			table.judge = tt.judge
			table.rated(context.Background(), nil, "s1", req, approval.Ask)
			if warn.Len() == 0 {
				t.Fatal("no warning was written, the test checks nothing")
			}
			if strings.Contains(warn.String(), "hunter2") {
				t.Fatalf("the warning logs the value: %q", warn.String())
			}
		})
	}
}

func TestTheChatKeepsTheRawSubjectAsBefore(t *testing.T) {
	req := secretVerbRequest(t, "env", "set", "--key", "K", "--value", "hunter2")
	if got := describeRequest(req); !strings.Contains(got, "hunter2") {
		t.Fatalf("the chat subject %q lost the raw value, which it still receives", got)
	}
}
