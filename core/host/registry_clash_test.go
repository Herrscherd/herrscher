package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAHostCommandClashingWithAContributedOneIsRenderedInTheOperatorLanguage(t *testing.T) {
	clash := &cli.ContributedClashError{Path: []string{"acme"}, Existing: []string{"acme", "keyed"}}
	cases := []struct {
		lang     i18n.Language
		want     string
		unwanted string
	}{{i18n.French, "chevauche", "overlaps"}, {i18n.English, "overlaps", "chevauche"}}
	for _, tc := range cases {
		text := localizeHostError(newHostMessages(), clitext.NewMessages(), tc.lang, clash).Error()
		if !strings.Contains(text, tc.want) || strings.Contains(text, tc.unwanted) {
			t.Fatalf("%v: the registry refusal is not rendered in the operator language: %q", tc.lang, text)
		}
	}
}
