package skillcmd

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func TestEveryReasonHasItsTextInBothLanguages(t *testing.T) {
	messages := clitext.NewMessages()
	for _, reason := range skilllibrary.Reasons() {
		key, ok := reasonKeys[reason]
		if !ok {
			t.Fatalf("reason %d has no key", reason)
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := messages.Text(lang, key, reasonParams(key))
			if err != nil {
				t.Fatalf("reason %d in %s: %v", reason, lang, err)
			}
			if text == "" || text == string(key) {
				t.Fatalf("reason %d in %s has no text: %q", reason, lang, text)
			}
		}
	}
}

func reasonParams(key clitext.Key) clitext.Params {
	if key == clitext.HostSkillReasonConditionUnknown {
		return clitext.Params{clitext.ParamReason: "cause"}
	}
	return nil
}
