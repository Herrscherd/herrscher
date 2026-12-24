package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestHubConfigReadsAContextDeltaThatIsNotABooleanAsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadHubConfig(clitext.NewMessages(), path)
	if err != nil || cfg.ContextDeltaEnabled() || len(cfg.Ignored) != 1 || cfg.Ignored[0].Key != "contextDelta" {
		t.Fatalf("loadHubConfig = %+v, %v, want the switch read as off and listed", cfg, err)
	}
}

func TestHubConfigRefusesAFileThatIsNotJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadHubConfig(clitext.NewMessages(), path); err == nil {
		t.Fatal("loadHubConfig accepted a config.json that is not JSON")
	}
}
