package manage

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestSetupLanguageReadsAHumanLocaleSpelling(t *testing.T) {
	for _, raw := range []string{"FR", "fr_FR"} {
		model := &setupModel{draft: newDraft(map[string]string{envLanguage: raw}, nil)}
		if got := model.language(); got != i18n.French {
			t.Fatalf("language for %q = %v, want French", raw, got)
		}
	}
}
