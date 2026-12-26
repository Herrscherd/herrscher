package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestABackendSwitchedOffInTheFileIsNotEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"backends": {"cedar": {"enabled": false}, "banyan": {}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BackendEnabled("cedar") || cfg.BackendEnabled("CEDAR") {
		t.Fatal("a backend set to enabled false is still enabled")
	}
	if !cfg.BackendEnabled("banyan") || !cfg.BackendEnabled("gravel") {
		t.Fatal("a backend without an enabled value, or one the file does not name, is not enabled")
	}
}

func TestASwitchEditedWithTheDocumentIsReadBackByLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	doc, err := ReadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = doc.Set(BackendEnabledKey("cedar"), "false"); err != nil {
		t.Fatalf("Set(%s): %v", BackendEnabledKey("cedar"), err)
	}
	if _, err = doc.Write(path); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BackendEnabled("cedar") {
		t.Fatalf("Load = %+v, want cedar switched off", cfg.Backends)
	}
}

func TestBackendEnabledKeyNamesTheVendorSwitch(t *testing.T) {
	if got := BackendEnabledKey("cedar"); got != "backends.cedar.enabled" {
		t.Fatalf("BackendEnabledKey = %q, want backends.cedar.enabled", got)
	}
}
