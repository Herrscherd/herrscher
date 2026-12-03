package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestHostWordsAreTranslated(t *testing.T) {
	t.Parallel()
	messages := clitext.NewMessages()
	cases := []struct {
		lang                   i18n.Language
		yes, no, absent, value string
	}{
		{i18n.English, "yes", "no", "absent", "1.2.3"},
		{i18n.French, "oui", "non", "absent", "1.2.3"},
	}
	for _, c := range cases {
		if got := yesNo(messages, c.lang, true); got != c.yes {
			t.Fatalf("yesNo(true) in %v = %q, want %q", c.lang, got, c.yes)
		}
		if got := yesNo(messages, c.lang, false); got != c.no {
			t.Fatalf("yesNo(false) in %v = %q, want %q", c.lang, got, c.no)
		}
		if got := orAbsent(messages, c.lang, ""); got != c.absent {
			t.Fatalf("orAbsent(\"\") in %v = %q, want %q", c.lang, got, c.absent)
		}
		if got := orAbsent(messages, c.lang, c.value); got != c.value {
			t.Fatalf("orAbsent(%q) in %v = %q, want the value itself", c.value, c.lang, got)
		}
	}
}
