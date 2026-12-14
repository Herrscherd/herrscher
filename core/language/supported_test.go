package language

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTableEntriesRoundTrip(t *testing.T) {
	for _, entry := range Table() {
		lang, err := Parse(entry.Lang.String())
		if err != nil || lang != entry.Lang {
			t.Fatalf("Parse(%q) = %v, %v, want %v", entry.Lang.String(), lang, err, entry.Lang)
		}
		if Effective(entry.Lang) != entry.Lang {
			t.Fatalf("Effective(%v) = %v, want itself", entry.Lang, Effective(entry.Lang))
		}
	}
}

func TestChoicesNamesEveryTagAndAuto(t *testing.T) {
	for _, entry := range Table() {
		choices := Choices(entry.Lang)
		for _, supported := range Supported() {
			if !strings.Contains(choices, supported.String()) {
				t.Fatalf("Choices(%v) = %q, misses %q", entry.Lang, choices, supported.String())
			}
		}
		if !strings.HasSuffix(choices, " "+entry.Or+" "+AutoTag) {
			t.Fatalf("Choices(%v) = %q, want it to end with %q", entry.Lang, choices, entry.Or+" "+AutoTag)
		}
	}
}

func TestChoicesInEnglishAndFrench(t *testing.T) {
	if got := Choices(i18n.English); got != "en, fr or auto" {
		t.Fatalf("Choices(English) = %q", got)
	}
	if got := Choices(i18n.French); got != "en, fr ou auto" {
		t.Fatalf("Choices(French) = %q", got)
	}
}

func TestUnsupportedFallsBackToFirstEntry(t *testing.T) {
	if got := Effective(i18n.Language(0)); got != Fallback() {
		t.Fatalf("Effective(0) = %v, want fallback %v", got, Fallback())
	}
	if _, err := Parse("klingon"); !errors.Is(err, ErrUnsupportedLang) {
		t.Fatal("Parse(klingon) accepted an unsupported tag")
	}
}
