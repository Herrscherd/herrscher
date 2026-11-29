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
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_LANG", "en")
	t.Setenv("HERRSCHER_INSTANCE_ID", "")
	t.Setenv("HERRSCHER_OWNER_ID", "")
	state := []byte(`{"home": {"id": "h", "type": "category"}, "sessions": []}`)
	if err := os.WriteFile(filepath.Join(dir, "state.json"), state, 0o600); err != nil {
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
