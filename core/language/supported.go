package language

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// AutoTag is the choice that follows the operator language instead of naming one.
const AutoTag = "auto"

// ErrUnsupportedLang reports a tag that names no language herrscher translates into. The text shown to a person is the catalogue message that matches it through errors.Is.
var ErrUnsupportedLang = errors.New("language: unsupported tag")

// Entry is one language herrscher translates into, with the word that joins its last two choices.
type Entry struct {
	Lang i18n.Language
	Or   string
}

// Table returns every supported language, English first. The first entry is the fallback.
func Table() []Entry {
	return []Entry{
		{Lang: i18n.English, Or: "or"},
		{Lang: i18n.French, Or: "ou"},
	}
}

// Supported returns the languages of Table.
func Supported() []i18n.Language {
	entries := Table()
	langs := make([]i18n.Language, 0, len(entries))
	for _, entry := range entries {
		langs = append(langs, entry.Lang)
	}
	return langs
}

// Fallback returns the language a missing or unsupported choice falls back to.
func Fallback() i18n.Language {
	return Table()[0].Lang
}

// Effective returns lang when it is supported, and Fallback otherwise.
func Effective(lang i18n.Language) i18n.Language {
	if slices.Contains(Supported(), lang) {
		return lang
	}
	return Fallback()
}

// Parse returns the supported language whose tag is text, and wraps ErrUnsupportedLang when none is.
func Parse(text string) (i18n.Language, error) {
	for _, entry := range Table() {
		if text == entry.Lang.String() {
			return entry.Lang, nil
		}
	}
	return 0, fmt.Errorf("%q: %w", text, ErrUnsupportedLang)
}

// FromLocale returns the supported language that a locale names, such as fr_FR.UTF-8 as found in the environment, and wraps ErrUnsupportedLang when none does.
func FromLocale(locale string) (i18n.Language, error) {
	lang, err := i18n.ParseLanguage(locale)
	if err != nil {
		return 0, fmt.Errorf("%q: %w", locale, ErrUnsupportedLang)
	}
	return Parse(lang.String())
}

// Choices lists the tags a person may type in lang, the auto choice last, such as "en, fr or auto".
func Choices(lang i18n.Language) string {
	return choices(lang, true)
}

// ChoicesWithoutAuto lists the tags a person may type in lang where auto is refused, such as "en or fr".
func ChoicesWithoutAuto(lang i18n.Language) string {
	return choices(lang, false)
}

func choices(lang i18n.Language, withAuto bool) string {
	joiner := Table()[0].Or
	for _, entry := range Table() {
		if entry.Lang == Effective(lang) {
			joiner = entry.Or
		}
	}
	tags := make([]string, 0, len(Table())+1)
	for _, entry := range Table() {
		tags = append(tags, entry.Lang.String())
	}
	if withAuto {
		tags = append(tags, AutoTag)
	}
	last := len(tags) - 1
	return strings.Join(tags[:last], ", ") + " " + joiner + " " + tags[last]
}
