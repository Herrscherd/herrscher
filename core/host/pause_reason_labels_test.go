package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestEveryPauseReasonHasALabelInEachLanguage(t *testing.T) {
	messages := clitext.NewMessages()
	for _, reason := range pause.Reasons() {
		key := pauseReasonLabel(reason)
		if key == "" {
			t.Fatalf("pause reason %s has no label", reason)
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if _, err := messages.Text(lang, key, nil); err != nil {
				t.Fatalf("label %s in %v: %v", key, lang, err)
			}
		}
	}
}
