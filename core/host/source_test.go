package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfiguredSourcePrefersTheLiveStateOverConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	writeSourceFile(t, filepath.Join(dir, "state.json"), `{"format":1,"source":"/live/checkout"}`)
	writeSourceFile(t, filepath.Join(dir, "config.json"), `{"source":"/config/checkout"}`)

	got, err := ConfiguredSource()
	if err != nil {
		t.Fatalf("ConfiguredSource: %v", err)
	}
	if got != "/live/checkout" {
		t.Fatalf("ConfiguredSource() = %q, want the live state source /live/checkout", got)
	}
}

func TestConfiguredSourceFallsBackToConfigWithoutALiveSource(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	writeSourceFile(t, filepath.Join(dir, "state.json"), `{"format":1}`)
	writeSourceFile(t, filepath.Join(dir, "config.json"), `{"source":"/config/checkout"}`)

	got, err := ConfiguredSource()
	if err != nil {
		t.Fatalf("ConfiguredSource: %v", err)
	}
	if got != "/config/checkout" {
		t.Fatalf("ConfiguredSource() = %q, want the config source /config/checkout", got)
	}
}

func writeSourceFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
