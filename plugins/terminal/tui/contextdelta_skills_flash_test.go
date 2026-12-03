package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestOpenSkillsLeavesTheFlashAloneBesideAContextDeltaReadAsOff(t *testing.T) {
	for _, body := range []string{`{"contextDelta": {"enabled": true}}`, `{"contextDelta": {"enabled": "yes"}}`} {
		t.Setenv("HOME", t.TempDir())
		state := t.TempDir()
		t.Setenv("HERRSCHER_STATE_DIR", state)
		if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		m := newTestModel()
		m.localize(i18n.English)
		m.openSkills()
		if m.flash != "" {
			t.Fatalf("%s: flash = %q, want none, the daemon warns about the ignored value", body, m.flash)
		}
	}
}
