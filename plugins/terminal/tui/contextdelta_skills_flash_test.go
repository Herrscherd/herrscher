package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestOpenSkillsFlashesAContextDeltaSwitchThatIsNotABoolean(t *testing.T) {
	cases := map[string]struct {
		lang i18n.Language
		want string
	}{
		"en": {i18n.English, "which is not a boolean"},
		"fr": {i18n.French, "pas un booléen"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			state := t.TempDir()
			t.Setenv("HERRSCHER_STATE_DIR", state)
			if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			m := newTestModel()
			m.localize(tc.lang)
			m.openSkills()
			requireFlash(t, m.flash, []string{"contextDelta.enabled", `"yes"`, tc.want})
		})
	}
}

func TestOpenSkillsLeavesTheFlashAloneForAValidContextDelta(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	state := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", state)
	if err := os.WriteFile(filepath.Join(state, "config.json"), []byte(`{"contextDelta": {"enabled": true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newTestModel()
	m.localize(i18n.English)
	m.openSkills()
	if m.flash != "" {
		t.Fatalf("flash = %q, want none for a valid config", m.flash)
	}
}
