package main

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestUnknownUsageViewNamesEveryView(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text, err := clitext.Text(lang, clitext.SpendModeUnknown, clitext.Params{clitext.ParamName: "x", clitext.ParamViews: clitext.Choices(usageViews())})
		if err != nil {
			t.Fatalf("in %v: %v", lang, err)
		}
		for _, view := range usageViews() {
			if !strings.Contains(text, view) {
				t.Fatalf("in %v: %q misses the view %q of its source", lang, text, view)
			}
		}
	}
}
