package language

import (
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// AutoTag is the choice that follows the operator language instead of naming one.
const AutoTag = "auto"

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
	for _, entry := range Table() {
		if entry.Lang == lang {
			return lang
		}
	}
	return Fallback()
}

// Parse returns the supported language whose tag is text, and false when none is.
func Parse(text string) (i18n.Language, bool) {
	for _, entry := range Table() {
		if text == entry.Lang.String() {
			return entry.Lang, true
		}
	}
	return 0, false
}

// Choices lists the tags a person may type in lang, the auto choice last, such as "en, fr or auto".
func Choices(lang i18n.Language) string {
	or := Table()[0].Or
	for _, entry := range Table() {
		if entry.Lang == Effective(lang) {
			or = entry.Or
		}
	}
	tags := make([]string, 0, len(Table())+1)
	for _, entry := range Table() {
		tags = append(tags, entry.Lang.String())
	}
	tags = append(tags, AutoTag)
	last := len(tags) - 1
	return strings.Join(tags[:last], ", ") + " " + or + " " + tags[last]
}
