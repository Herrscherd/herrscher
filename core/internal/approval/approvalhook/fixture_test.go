package approvalhook

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
)

const (
	testSocket  = "/run/herrscher/test.sock"
	bashPayload = `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git push"}}`
)

type outcome struct {
	decision string
	reason   string
	warned   string
	raw      string
	input    map[string]any
}

func inSession(name string) string {
	return map[string]string{envx.SessionVar: "s1", envx.SessionTokenVar: "token-s1"}[name]
}

func overSocket(path string) func(*Needs) {
	return func(needs *Needs) {
		needs.Getenv = func(name string) string {
			if name == approvalsock.EnvApprovalSocket {
				return path
			}
			return ""
		}
	}
}

func inFrench(needs *Needs) { needs.Language = i18n.French }

func answering(answer string) func(*Needs) {
	return func(needs *Needs) {
		needs.Ask = func(context.Context, Call) (string, bool, error) { return answer, true, nil }
	}
}

func failing(err error) func(*Needs) {
	return func(needs *Needs) {
		needs.Ask = func(context.Context, Call) (string, bool, error) { return "", true, err }
	}
}

func withoutDaemon(needs *Needs) {
	needs.Ask = func(context.Context, Call) (string, bool, error) { return "", false, nil }
}

func testNeeds(t *testing.T, changes ...func(*Needs)) Needs {
	t.Helper()
	needs := Needs{
		Messages:   clitext.NewMessages(),
		Language:   i18n.English,
		Getenv:     inSession,
		AnswerWait: time.Minute,
		Socket:     func() string { return testSocket },
		Ask: func(context.Context, Call) (string, bool, error) {
			t.Error("the daemon must not be asked about this call")
			return "", false, nil
		},
	}
	for _, change := range changes {
		change(&needs)
	}
	return needs
}

func answered(ctx context.Context, t *testing.T, in string, changes ...func(*Needs)) outcome {
	t.Helper()
	var out, warn bytes.Buffer
	needs := testNeeds(t, changes...)
	needs.Out, needs.Warn = &out, &warn
	if err := New(needs).Answer(ctx, strings.NewReader(in)); err != nil {
		t.Fatalf("the hook could not deliver its decision: %v", err)
	}
	var got struct {
		HookSpecificOutput struct {
			HookEventName            string         `json:"hookEventName"`
			PermissionDecision       string         `json:"permissionDecision"`
			PermissionDecisionReason string         `json:"permissionDecisionReason"`
			UpdatedInput             map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("the hook wrote unparseable json %q: %v", out.String(), err)
	}
	if got.HookSpecificOutput.HookEventName != "PreToolUse" {
		t.Fatalf("hookEventName %q", got.HookSpecificOutput.HookEventName)
	}
	return outcome{
		decision: got.HookSpecificOutput.PermissionDecision,
		reason:   got.HookSpecificOutput.PermissionDecisionReason,
		input:    got.HookSpecificOutput.UpdatedInput,
		warned:   strings.TrimSuffix(warn.String(), "\n"),
		raw:      out.String() + warn.String(),
	}
}

func assertRefused(t *testing.T, got outcome, want string) {
	t.Helper()
	if got.decision != "deny" || got.reason != want {
		t.Fatalf("got %q/%q, want deny/%q", got.decision, got.reason, want)
	}
	if got.warned != want {
		t.Fatalf("the warning is %q, want %q", got.warned, want)
	}
}
