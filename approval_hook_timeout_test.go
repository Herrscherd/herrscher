package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

type hookSettings struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func TestTheApprovalHookClaudeIsGivenOutlivesTheLongestAnswer(t *testing.T) {
	stateDir, worktree := t.TempDir(), t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	statePath := filepath.Join(stateDir, "state.json")
	sessions := []map[string]string{{"name": "s1", "vendor": "claude", "worktree": worktree}}
	raw, err := json.Marshal(map[string]any{"format": 1, "sessions": sessions})
	if err != nil {
		t.Fatal(err)
	}
	if writeErr := os.WriteFile(statePath, raw, 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	reg, err := host.NewRegistry(t.Context(), clitext.NewMessages(), host.NewMessages(), nil, host.Options{Runtime: testRuntime(t), Instance: host.IDSetting{Value: "inst"}, StatePath: statePath, OwnsState: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, runErr := reg.Dispatch(t.Context(), strings.Fields("session set-mode --name s1 --mode strict")); runErr != nil {
		t.Fatalf("set-mode: %v", runErr)
	}
	written, err := os.ReadFile(filepath.Join(worktree, ".claude", "settings.local.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings hookSettings
	if parseErr := json.Unmarshal(written, &settings); parseErr != nil {
		t.Fatal(parseErr)
	}
	groups := settings.Hooks["PreToolUse"]
	if len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("settings.local.json holds no single approval hook:\n%s", written)
	}
	allowed, longest := time.Duration(groups[0].Hooks[0].Timeout)*time.Second, host.HookAnswerWait()
	if allowed <= longest {
		t.Fatalf("claude stops the approval hook after %s, while an answer is honoured for %s: the tool call would run unanswered", allowed, longest)
	}
}
