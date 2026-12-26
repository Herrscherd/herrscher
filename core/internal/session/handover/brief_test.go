package handover

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTheBriefIsWrittenInTheLanguageOfTheSource(t *testing.T) {
	for lang, want := range map[i18n.Language]string{
		i18n.French:  briefOrder + " Write the brief in French.",
		i18n.English: briefOrder + " Write the brief in English.",
		0:            briefOrder,
	} {
		t.Run(lang.String(), func(t *testing.T) {
			source := alpha()
			source.Language = lang
			desk := newWorld(source).desk()
			var asked string
			desk.needs.Ask = func(_ context.Context, _, task string) (string, error) {
				asked = task
				return "BRIEF", nil
			}
			if _, err := desk.HandOver(t.Context(), Order{Source: "alpha", Target: "beta"}); err != nil {
				t.Fatal(err)
			}
			if asked != want {
				t.Fatalf("asked %q, want %q", asked, want)
			}
		})
	}
}
