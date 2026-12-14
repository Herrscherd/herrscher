package language

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestChoicesNamesEverySupportedLanguageThenAuto(t *testing.T) {
	if got := Choices(); got != "en, fr or auto" {
		t.Fatalf("Choices = %q, want %q", got, "en, fr or auto")
	}
}

func TestNamedAcceptsOnlyTheExactTagOfASupportedLanguage(t *testing.T) {
	if lang, ok := Named("fr"); !ok || lang != i18n.French {
		t.Fatalf("Named(fr) = %v, %v, want French", lang, ok)
	}
	for _, name := range []string{"fr_FR.UTF-8", "auto", "de", ""} {
		if _, ok := Named(name); ok {
			t.Fatalf("Named(%q) accepted a name that is not a supported tag", name)
		}
	}
}
