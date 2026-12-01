package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/host"
)

func TestApprovalHookRefusesTheToolCallWhenItsEnvFileIsMissing(t *testing.T) {
	outsideAnySession(t)
	unsetForTest(t, implicitEnvFileVar)
	missing := filepath.Join(t.TempDir(), "absent.env")
	t.Setenv(host.EnvFileVar, missing)

	code, stdout, _ := runCaptured(t, "approve", "hook")

	if code != hookBlockingExit {
		t.Fatalf("exit = %d, want %d so Claude Code blocks the tool call", code, hookBlockingExit)
	}
	var decision struct {
		HookSpecificOutput struct {
			HookEventName            string `json:"hookEventName"`
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &decision); err != nil {
		t.Fatalf("stdout %q is not a hook decision: %v", stdout, err)
	}
	got := decision.HookSpecificOutput
	if got.HookEventName != "PreToolUse" || got.PermissionDecision != "deny" {
		t.Fatalf("decision = %+v, want a PreToolUse deny", got)
	}
	if !strings.Contains(got.PermissionDecisionReason, missing) {
		t.Fatalf("reason %q must name the missing env file", got.PermissionDecisionReason)
	}
}
