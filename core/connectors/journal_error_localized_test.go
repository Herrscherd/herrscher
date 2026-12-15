package connectors

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

func TestJournalErrorSentinelsRenderInTheOperatorLanguage(t *testing.T) {
	for _, changes := range []bool{false, true} {
		err := &JournalError{Changes: changes, Cause: errors.New("disk full")}
		sentinels := localized.Sentinels(err)
		if len(sentinels) != 1 {
			t.Fatalf("changes=%v: got %d sentinels, want 1", changes, len(sentinels))
		}
		key := sentinels[0].Key()
		english, englishErr := clitext.Text(i18n.English, key, nil)
		if englishErr != nil || english != sentinels[0].Error() {
			t.Fatalf("changes=%v: English = %q, %v, want %q", changes, english, englishErr, sentinels[0].Error())
		}
		french, frenchErr := clitext.Text(i18n.French, key, nil)
		if frenchErr != nil {
			t.Fatalf("changes=%v: French error: %v", changes, frenchErr)
		}
		if french == english || french == "" {
			t.Fatalf("changes=%v: French = %q, want a translation of %q", changes, french, english)
		}
	}
}
