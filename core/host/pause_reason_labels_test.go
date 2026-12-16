package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEveryPauseReasonHasALabelInEachLanguage(t *testing.T) {
	messages := newHostMessages()
	for _, reason := range state.PauseReasons() {
		key := pauseReasonLabel(reason)
		if key == "" {
			t.Fatalf("pause reason %s has no label", reason)
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := messages.plain(lang, key); err != nil {
				t.Fatalf("label %s in %v: %v", key, lang, err)
			}
		}
	}
}
