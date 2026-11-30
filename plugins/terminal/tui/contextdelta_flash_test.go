package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestLoadContextLimitsFlashesAContextDeltaSwitchThatIsNotABoolean(t *testing.T) {
	cases := map[string]struct {
		lang i18n.Language
		want string
	}{
		"en": {i18n.English, "which is not a boolean"},
		"fr": {i18n.French, "pas un booléen"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			flash := flashForInvalidContextDelta(t, tc.lang)
			requireFlash(t, flash, []string{"contextDelta.enabled", `"yes"`, tc.want})
		})
	}
}

func flashForInvalidContextDelta(t *testing.T, lang i18n.Language) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newTestModel()
	m.localize(lang)
	m.loadContextLimits(path, func(string) string { return "" })
	return m.flash
}

func requireFlash(t *testing.T, flash string, fragments []string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(flash, fragment) {
			t.Fatalf("flash = %q, want it to contain %q", flash, fragment)
		}
	}
	if strings.Contains(flash, "contextLimits") {
		t.Fatalf("flash = %q, names contextLimits for a contextDelta problem", flash)
	}
	if strings.Contains(flash, "contextdelta-enabled-value") {
		t.Fatalf("flash = %q, shows the raw marker", flash)
	}
}
