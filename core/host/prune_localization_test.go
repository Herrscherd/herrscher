package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgecall"
)

func TestTooManyEditsReachesTheOperatorInFrenchWithoutTheEnglishText(t *testing.T) {
	localized := errortext.Localize(clitext.NewMessages(), i18n.French, bridgecall.ErrTooManyEdits).Error()
	want, textErr := clitext.Text(i18n.French, clitext.Key("cli.host.fault.too_many_edits"), nil)
	if textErr != nil {
		t.Fatalf("French text of cli.host.fault.too_many_edits: %v", textErr)
	}
	if localized != want {
		t.Fatalf("localized error = %q, want the French phrase %q", localized, want)
	}
	if strings.Contains(localized, bridgecall.ErrTooManyEdits.Error()) {
		t.Fatalf("localized error = %q, still carries the English text %q", localized, bridgecall.ErrTooManyEdits.Error())
	}
}
