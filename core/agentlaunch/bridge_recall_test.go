package agentlaunch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/bridge"
)

func TestRecallSettingsReadsTheFileBesideTheState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	if err := os.WriteFile(filepath.Join(dir, "memory-recall-settings.json"), []byte(`{"items":4,"budgetTokens":320}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := RecallSettings(statePath)()
	if err != nil || got != (bridge.RecallSettings{Items: 4, Tokens: 320}) {
		t.Fatalf("RecallSettings() = %+v, %v, want the stored settings", got, err)
	}
}

func TestRecallSettingsIsEmptyWithoutAFile(t *testing.T) {
	got, err := RecallSettings(filepath.Join(t.TempDir(), "state.json"))()
	if err != nil || got != (bridge.RecallSettings{}) {
		t.Fatalf("RecallSettings() = %+v, %v, want nothing set", got, err)
	}
}

func TestRecallSettingsNamesAnUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memory-recall-settings.json")
	if err := os.WriteFile(path, []byte(`{"items":4,"unknown":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := RecallSettings(filepath.Join(dir, "state.json"))()
	file, ok := errors.AsType[*bridge.RecallFileError](err)
	if !ok || file.Path != path {
		t.Fatalf("RecallSettings() error = %v, want a recall file error naming %s", err, path)
	}
}

func TestRecallSettingsRefusesANegativeValue(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "memory-recall-settings.json"), []byte(`{"items":-1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RecallSettings(filepath.Join(dir, "state.json"))(); err == nil {
		t.Fatal("a negative item count must be refused")
	}
}

func TestBudgetsWithoutAgentKeepTheRecallReader(t *testing.T) {
	recall := func() (bridge.RecallSettings, error) { return bridge.RecallSettings{Tokens: 300}, nil }
	got := Budgets(t.TempDir(), "", recall)
	if got.Agent != "" || got.Memory != nil || got.Skills != nil || got.Recall == nil {
		t.Fatalf("Budgets(no agent) = %+v, want only the host recall reader", got)
	}
}
