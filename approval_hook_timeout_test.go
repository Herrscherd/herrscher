package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/instance"
)

type hookSettings struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Command string `json:"command"`
			Timeout int    `json:"timeout"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func TestTheApprovalHookABackendIsGivenOutlivesTheLongestAnswer(t *testing.T) {
	checked := 0
	for _, backend := range plugin.Default.Backends() {
		if backend.Manifest.Capabilities.Gate == contracts.GrainTool {
			checked += checkApprovalHooks(t, backend.Manifest.Kind)
		}
	}
	if checked == 0 {
		t.Fatal("no installed backend was given an approval hook")
	}
}

func checkApprovalHooks(t *testing.T, kind string) int {
	t.Helper()
	stateDir, worktree := t.TempDir(), t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	statePath := filepath.Join(stateDir, "state.json")
	sessions := []map[string]string{{"name": "s1", "vendor": kind, "worktree": worktree}}
	raw, err := json.Marshal(map[string]any{"sessions": sessions})
	if err != nil {
		t.Fatal(err)
	}
	if writeErr := os.WriteFile(statePath, raw, 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	reg, err := host.NewRegistry(t.Context(), clitext.NewMessages(), nil, host.Options{Runtime: testRuntime(t), Instance: instance.Request{Instance: instance.Setting{Value: "inst"}}, StatePath: statePath, OwnsState: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, runErr := reg.Dispatch(t.Context(), strings.Fields("session set-mode --name s1 --mode strict")); runErr != nil {
		t.Fatalf("set-mode: %v", runErr)
	}
	timeouts := hookTimeouts(t, worktree)
	for _, allowed := range timeouts {
		if longest := agenttools.HookAnswerWait(); allowed <= longest {
			t.Errorf("%s stops the approval hook after %s, while an answer is honoured for %s: the tool call would run unanswered", kind, allowed, longest)
		}
	}
	return len(timeouts)
}

func hookTimeouts(t *testing.T, worktree string) []time.Duration {
	t.Helper()
	var timeouts []time.Duration
	err := filepath.WalkDir(worktree, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		written, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var settings hookSettings
		if err := json.Unmarshal(written, &settings); err != nil {
			return err
		}
		for _, group := range settings.Hooks["PreToolUse"] {
			for _, hook := range group.Hooks {
				timeouts = append(timeouts, time.Duration(hook.Timeout)*time.Second)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return timeouts
}
