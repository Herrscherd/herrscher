package language

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestChoicesNamesEverySupportedLanguageThenAuto(t *testing.T) {
	if got := Choices(); got != "en, fr or auto" {
		t.Fatalf("Choices = %q, want %q", got, "en, fr or auto")
	}
}

func TestFromLocaleReadsTagsAndLocalesOfAFrenchSpeaker(t *testing.T) {
	for _, locale := range []string{"fr", "FR", "fr_FR", "fr_FR.UTF-8"} {
		if lang, err := FromLocale(locale); err != nil || lang != i18n.French {
			t.Fatalf("FromLocale(%q) = %v, %v, want French", locale, lang, err)
		}
	}
}

func TestFromLocaleWrapsErrUnsupportedLangForWhatNamesNoLanguage(t *testing.T) {
	for _, locale := range []string{"auto", "klingon", ""} {
		if _, err := FromLocale(locale); !errors.Is(err, ErrUnsupportedLang) {
			t.Fatalf("FromLocale(%q) = %v, want ErrUnsupportedLang", locale, err)
		}
	}
}
