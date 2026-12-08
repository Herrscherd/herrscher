package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func trackSettingsFile(t *testing.T, wt string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q"}, {"add", ".claude/settings.json"}} {
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", wt}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

func agentSettingsDocument(t *testing.T, wt string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(wt, ".claude", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	document, err := decodeSettingsObject(raw)
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func TestAgentGenerationKeepsTheHooksAndTheDenyOfAGitTrackedSettingsFile(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	writeSettingsFile(t, wt, operatorSettings)
	trackSettingsFile(t, wt)
	if err := a.MaterializeAs(t.Context(), wt, "/bin/herrscher"); err != nil {
		t.Fatal(err)
	}
	document := agentSettingsDocument(t, wt)
	hooks := compactJSON(t, document[keyHooks])
	if !strings.Contains(hooks, `"command":"mine"`) {
		t.Fatalf("hooks = %s, want the operator's own hook kept", hooks)
	}
	if !strings.Contains(hooks, "approve hook") {
		t.Fatalf("hooks = %s, want the approval hook added", hooks)
	}
	permissions, ok := decodeObject(document[keyPermissions])
	if !ok {
		t.Fatalf("permissions = %s, want an object", document[keyPermissions])
	}
	if deny := compactJSON(t, permissions["deny"]); deny != `["Bash(rm:*)"]` {
		t.Fatalf("permissions.deny = %s, want the operator's deny kept", deny)
	}
}

func TestAgentGenerationRefusesAManagedSettingTheFileSetsByHand(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	const handSet = `{"permissions":{"defaultMode":"plan"}}`
	writeSettingsFile(t, wt, handSet)
	err := a.Materialize(t.Context(), wt)
	keyErr, ok := errors.AsType[*SettingsKeyError](err)
	if !ok {
		t.Fatalf("Materialize = %v, want a SettingsKeyError", err)
	}
	if keyErr.Key != "permissions.defaultMode" {
		t.Fatalf("refused key = %q, want permissions.defaultMode", keyErr.Key)
	}
	raw, readErr := os.ReadFile(filepath.Join(wt, ".claude", "settings.json"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !bytes.Equal(raw, []byte(handSet)) {
		t.Fatalf("the refused settings file changed to %s", raw)
	}
}

func TestAgentClearRemovesWhatTheGenerationAddedAndKeepsTheRest(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	writeSettingsFile(t, wt, operatorSettings)
	if err := a.MaterializeAs(t.Context(), wt, "/bin/herrscher"); err != nil {
		t.Fatal(err)
	}
	if err := ClearMCP(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	document := agentSettingsDocument(t, wt)
	if _, managed := document[managedServersKey]; managed {
		t.Fatal("the managed server list survived the clear")
	}
	if hooks := compactJSON(t, document[keyHooks]); hooks != `{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"mine"}]}]}` {
		t.Fatalf("hooks after the clear = %s, want the operator's hook only", hooks)
	}
	permissions, ok := decodeObject(document[keyPermissions])
	if !ok {
		t.Fatalf("permissions after the clear = %s, want the operator's object", document[keyPermissions])
	}
	if _, defaulted := permissions["defaultMode"]; defaulted {
		t.Fatal("the defaultMode the generation wrote survived the clear")
	}
	if deny := compactJSON(t, permissions["deny"]); deny != `["Bash(rm:*)"]` {
		t.Fatalf("permissions.deny after the clear = %s, want the operator's deny", deny)
	}
}

func TestAgentClearKeepsAManagedValueEditedByHandAndSaysSo(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	writeSettingsFile(t, wt, operatorSettings)
	if err := a.MaterializeAs(t.Context(), wt, "/bin/herrscher"); err != nil {
		t.Fatal(err)
	}
	editDefaultMode(t, wt, "plan")
	err := ClearMCP(t.Context(), wt)
	drift, ok := errors.AsType[*SettingsDriftError](err)
	if !ok {
		t.Fatalf("ClearMCP = %v, want a SettingsDriftError", err)
	}
	if len(drift.Keys) != 1 || drift.Keys[0] != "permissions.defaultMode" {
		t.Fatalf("drifted keys = %v, want permissions.defaultMode", drift.Keys)
	}
	permissions, ok := decodeObject(agentSettingsDocument(t, wt)[keyPermissions])
	if !ok {
		t.Fatal("permissions vanished on the clear")
	}
	if mode := compactJSON(t, permissions["defaultMode"]); mode != `"plan"` {
		t.Fatalf("defaultMode after the clear = %s, want the hand edit kept", mode)
	}
	if deny := compactJSON(t, permissions["deny"]); deny != `["Bash(rm:*)"]` {
		t.Fatalf("permissions.deny after the clear = %s, want the operator's deny", deny)
	}
}

func TestAgentGenerationDoesNotRewriteAnUnchangedSettingsFile(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	writeSettingsFile(t, wt, operatorSettings)
	if err := a.MaterializeAs(t.Context(), wt, "/bin/herrscher"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(wt, ".claude", "settings.json")
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	if err := a.MaterializeAs(t.Context(), wt, "/bin/herrscher"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(past) {
		t.Fatalf("the unchanged settings file was rewritten (mtime %s)", info.ModTime())
	}
}

func editDefaultMode(t *testing.T, wt, mode string) {
	t.Helper()
	document := agentSettingsDocument(t, wt)
	permissions, ok := decodeObject(document[keyPermissions])
	if !ok {
		t.Fatal("no permissions object to edit")
	}
	permissions["defaultMode"] = json.RawMessage(`"` + mode + `"`)
	encoded, err := json.Marshal(permissions)
	if err != nil {
		t.Fatal(err)
	}
	document[keyPermissions] = encoded
	out, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".claude", "settings.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func compactJSON(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}
