package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
)

const testSettingsName = "settings.json"

func rtkCounterDir(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	counter := filepath.Join(t.TempDir(), "calls")
	body := "#!/bin/sh\necho call >> " + counter + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, rtk.Binary), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return dir, counter
}

func noRTKCalls(t *testing.T, counter string) {
	t.Helper()
	if _, err := os.Stat(counter); err == nil {
		t.Fatal("rtk was executed")
	}
}

func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func writeClaudeSettings(t *testing.T, dir, name, body string) {
	t.Helper()
	claude := filepath.Join(dir, ".claude")
	if err := os.MkdirAll(claude, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claude, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func rtkHookBashPayload(t *testing.T, command string) string {
	t.Helper()
	return `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":` + jsonString(t, command) + `}}`
}

func jsonString(t *testing.T, value string) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func runHookWithDecision(t *testing.T, cwd, command, decision string, rtkOn bool) (map[string]any, string) {
	t.Helper()
	t.Setenv(SessionVar, "s1")
	t.Setenv(TokenVar, "token")
	t.Setenv(approvalsock.EnvApprovalSocket, "")
	if cwd != "" {
		t.Chdir(cwd)
	}
	ask := func(context.Context, []string) (string, bool, error) {
		return `{"decision":"` + decision + `"}`, true, nil
	}
	var out, errOut strings.Builder
	err := runPermissionHook(context.Background(), NewMessages(), strings.NewReader(rtkHookBashPayload(t, command)), &out, &errOut, func() string { return "" }, time.Second, ask, rtkRewriter(rtkOn))
	if err != nil {
		t.Fatalf("runPermissionHook: %v", err)
	}
	var answer struct {
		HookSpecificOutput struct {
			PermissionDecision string         `json:"permissionDecision"`
			UpdatedInput       map[string]any `json:"updatedInput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out.String()), &answer); err != nil {
		t.Fatalf("hook answer %q: %v", out.String(), err)
	}
	if answer.HookSpecificOutput.PermissionDecision != decision {
		t.Fatalf("decision = %q, want %q", answer.HookSpecificOutput.PermissionDecision, decision)
	}
	command2, ok := answer.HookSpecificOutput.UpdatedInput[inputCommand].(string)
	if !ok {
		return answer.HookSpecificOutput.UpdatedInput, ""
	}
	return answer.HookSpecificOutput.UpdatedInput, command2
}

func TestAllowedReadOnlyCommandIsRewrittenToCondense(t *testing.T) {
	isolateHome(t)
	dir, counter := rtkCounterDir(t)
	_, rewritten := runHookWithDecision(t, dir, "rg foo", decisionAllow, true)
	if !strings.Contains(rewritten, " condense --filter rg -- rg foo") {
		t.Fatalf("rewritten command = %q", rewritten)
	}
	noRTKCalls(t, counter)
}

func TestTheHookNeverExecutesRTKForAnyDecision(t *testing.T) {
	isolateHome(t)
	dir, counter := rtkCounterDir(t)
	for _, decision := range []string{decisionAllow, "deny"} {
		runHookWithDecision(t, dir, "git status", decision, true)
	}
	noRTKCalls(t, counter)
}

func TestDenyDecisionIsNeverRewritten(t *testing.T) {
	isolateHome(t)
	dir, _ := rtkCounterDir(t)
	updated, _ := runHookWithDecision(t, dir, "rg foo", "deny", true)
	if updated != nil {
		t.Fatalf("a deny carried updatedInput %v", updated)
	}
}

func TestCommandsNotCondensedAreAllowedAsWritten(t *testing.T) {
	isolateHome(t)
	dir, _ := rtkCounterDir(t)
	updated, _ := runHookWithDecision(t, dir, "ls -la", decisionAllow, true)
	if updated != nil {
		t.Fatalf("an unlisted command was rewritten: %v", updated)
	}
}

func TestSwitchOffNeverRewrites(t *testing.T) {
	isolateHome(t)
	dir, _ := rtkCounterDir(t)
	updated, _ := runHookWithDecision(t, dir, "rg foo", decisionAllow, false)
	if updated != nil {
		t.Fatalf("switch off rewrote: %v", updated)
	}
}

func TestAnAskRuleBlocksTheRewrite(t *testing.T) {
	isolateHome(t)
	dir, counter := rtkCounterDir(t)
	writeClaudeSettings(t, dir, "settings.json", `{"permissions":{"ask":["Bash(rg:*)"]}}`)
	updated, _ := runHookWithDecision(t, dir, "rg foo", decisionAllow, true)
	if updated != nil {
		t.Fatalf("an ask rule did not stop the rewrite: %v", updated)
	}
	noRTKCalls(t, counter)
}

func TestADenyRuleBlocksTheRewrite(t *testing.T) {
	isolateHome(t)
	dir, counter := rtkCounterDir(t)
	writeClaudeSettings(t, dir, "settings.local.json", `{"permissions":{"deny":["Bash(rg *)"]}}`)
	updated, _ := runHookWithDecision(t, dir, "rg foo", decisionAllow, true)
	if updated != nil {
		t.Fatalf("a deny rule did not stop the rewrite: %v", updated)
	}
	noRTKCalls(t, counter)
}

func TestAnAskRuleInTheOperatorHomeBlocksTheRewrite(t *testing.T) {
	home := isolateHome(t)
	dir, _ := rtkCounterDir(t)
	writeClaudeSettings(t, home, testSettingsName, `{"permissions":{"ask":["Bash"]}}`)
	updated, _ := runHookWithDecision(t, dir, "rg foo", decisionAllow, true)
	if updated != nil {
		t.Fatalf("an operator ask rule did not stop the rewrite: %v", updated)
	}
}

func TestAUserRTKHookBlocksTheRewrite(t *testing.T) {
	isolateHome(t)
	dir, _ := rtkCounterDir(t)
	writeClaudeSettings(t, dir, "settings.json", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"rtk hook claude"}]}]}}`)
	updated, _ := runHookWithDecision(t, dir, "rg foo", decisionAllow, true)
	if updated != nil {
		t.Fatalf("a user rtk hook did not stop the rewrite: %v", updated)
	}
}

func TestAbsentRTKLeavesTheCommandAsWritten(t *testing.T) {
	isolateHome(t)
	t.Setenv("PATH", t.TempDir())
	updated, _ := runHookWithDecision(t, "", "rg foo", decisionAllow, true)
	if updated != nil {
		t.Fatalf("absent rtk rewrote: %v", updated)
	}
}

func TestGitDiffIsCondensedWithItsArgv(t *testing.T) {
	isolateHome(t)
	dir, _ := rtkCounterDir(t)
	_, rewritten := runHookWithDecision(t, dir, "git diff --stat", decisionAllow, true)
	if !strings.Contains(rewritten, "--filter git-diff -- git diff --stat") {
		t.Fatalf("rewritten command = %q", rewritten)
	}
}

func TestCondenseCommandQuotesEachWord(t *testing.T) {
	got := condenseCommand("/opt/it's/herrscher", rtk.Plan{Filter: "rg", Argv: []string{"rg", "it's", "$HOME"}})
	want := `'/opt/it'\''s/herrscher' condense --filter rg -- rg 'it'\''s' '$HOME'`
	if got != want {
		t.Fatalf("condenseCommand = %s\nwant %s", got, want)
	}
}

func TestMeasuredRTKReadsTheOperatorSettingsNotTheDaemonDirectory(t *testing.T) {
	home := isolateHome(t)
	dir, _ := rtkCounterDir(t)
	writeClaudeSettings(t, dir, "settings.json", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"rtk hook claude"}]}]}}`)
	t.Chdir(dir)
	if measuredRTK().UserHook {
		t.Fatal("health read the project settings of the daemon directory")
	}
	writeClaudeSettings(t, home, "settings.json", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"command":"rtk hook claude"}]}]}}`)
	if !measuredRTK().UserHook {
		t.Fatal("health missed the operator's own rtk hook")
	}
}

func TestAnUnansweredHookNeverRewrites(t *testing.T) {
	isolateHome(t)
	dir, counter := rtkCounterDir(t)
	t.Setenv(SessionVar, "s1")
	t.Setenv(TokenVar, "token")
	t.Setenv(approvalsock.EnvApprovalSocket, "")
	t.Chdir(dir)
	noDaemon := func(context.Context, []string) (string, bool, error) {
		return "", false, nil
	}
	var out, errOut strings.Builder
	err := runPermissionHook(context.Background(), NewMessages(), strings.NewReader(rtkHookBashPayload(t, "rg foo")), &out, &errOut, func() string { return "" }, time.Second, noDaemon, rtkRewriter(true))
	if err != nil {
		t.Fatalf("runPermissionHook: %v", err)
	}
	if strings.Contains(out.String(), "updatedInput") {
		t.Fatalf("a hook without an answer rewrote the command: %s", out.String())
	}
	noRTKCalls(t, counter)
}
