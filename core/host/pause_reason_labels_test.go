package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEveryPauseReasonHasALabelInEachLanguage(t *testing.T) {
	if len(pauseReasonLabels) != len(state.PauseReasons()) {
		t.Fatalf("%d labels for %d pause reasons", len(pauseReasonLabels), len(state.PauseReasons()))
	}
	messages := newHostMessages()
	for _, reason := range state.PauseReasons() {
		key, ok := pauseReasonLabels[reason]
		if !ok {
			t.Fatalf("pause reason %s has no label", reason)
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := messages.plain(lang, key); err != nil {
				t.Fatalf("label %s in %v: %v", key, lang, err)
			}
		}
	}
}
