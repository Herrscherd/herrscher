package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestLoadContextLimitsKeepsTheLimitsBesideAContextDeltaReadAsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}, "contextLimits": {"cedar": 123456}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newTestModel()
	m.localize(i18n.English)
	m.loadContextLimits(path, func(string) string { return "" })
	if m.flash != "" || m.limits.Limit("cedar") != 123456 {
		t.Fatalf("flash %q, cedar limit %d, want no flash and the configured limit", m.flash, m.limits.Limit("cedar"))
	}
}
