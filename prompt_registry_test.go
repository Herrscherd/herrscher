//go:build unix

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
)

func format0StateDir(t *testing.T) string {
	t.Helper()
	return stateDirHolding(t, `{"home": {"id": "h", "type": "category"}, "sessions": []}`)
}

func stateDirHolding(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_LANG", "en")
	t.Setenv("HERRSCHER_INSTANCE_ID", "")
	t.Setenv("HERRSCHER_OWNER_ID", "")
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestThePromptRegistryMigratesAnOldStateWhenTheStateLockIsFree(t *testing.T) {
	dir := format0StateDir(t)
	if _, err := newPromptRegistry(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), config.Config{Instance: "work"}, i18n.English); err != nil {
		t.Fatalf("prompt registry on a format 0 state = %v, want it migrated", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var migrated struct {
		Format     int    `json:"format"`
		InstanceID string `json:"instanceID"`
	}
	if err := json.Unmarshal(data, &migrated); err != nil {
		t.Fatal(err)
	}
	if migrated.Format == 0 || migrated.InstanceID != "work" {
		t.Fatalf("state after the prompt registry = format %d id %q, want it migrated under work", migrated.Format, migrated.InstanceID)
	}
}

func TestThePromptRegistryRefusesAnOldStateWhileAnotherProcessHoldsTheStateLock(t *testing.T) {
	dir := format0StateDir(t)
	unlock, err := host.LockState(host.NewMessages(), filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	_, err = newPromptRegistry(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), config.Config{Instance: "work"}, i18n.English)
	if err == nil || !strings.Contains(err.Error(), "restart the daemon") {
		t.Fatalf("prompt registry with the state lock held = %v, want the refusal of a state not migrated yet", err)
	}
	data, readErr := os.ReadFile(filepath.Join(dir, "state.json"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if strings.Contains(string(data), `"format"`) {
		t.Fatalf("a refused prompt registry migrated the state:\n%s", data)
	}
}

const boundTriageState = `{"format": 1, "instanceID": "work", "home": {"id": "h", "type": "category"}, "sessions": [{"name": "triage", "channelID": "1180000000000000201", "type": "thread", "cmd": "claude"}]}`

func TestSessionGatewaysWithNoDaemonRebindsUnderTheStateLock(t *testing.T) {
	dir := stateDirHolding(t, boundTriageState)
	t.Setenv("HERRSCHER_INSTANCE_ID", "work")
	if err := runSession(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), []string{"gateways", "triage", "discord"}); err != nil {
		t.Fatalf("session gateways with no daemon = %v, want the state rewritten", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var written struct {
		Sessions []struct {
			Name     string   `json:"name"`
			Gateways []string `json:"gateways"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatal(err)
	}
	if len(written.Sessions) != 1 || len(written.Sessions[0].Gateways) != 1 || written.Sessions[0].Gateways[0] != "discord" {
		t.Fatalf("state after session gateways:\n%s\nwant triage bound to discord", data)
	}
}

func TestSessionGatewaysRefusesToWriteWhileAnotherProcessHoldsTheStateLock(t *testing.T) {
	dir := stateDirHolding(t, boundTriageState)
	t.Setenv("HERRSCHER_INSTANCE_ID", "work")
	unlock, err := host.LockState(host.NewMessages(), filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	before := stateBytes(t, dir)
	if err := runSession(t.Context(), testRuntime(t), testMessages(), host.NewMessages(), []string{"gateways", "triage", "discord"}); err == nil {
		t.Fatal("session gateways with the state lock held and no daemon succeeded, want it refused")
	}
	assertStateBytes(t, dir, before)
}
