package language

import (
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Supported returns every language herrscher translates into, English first.
func Supported() []i18n.Language {
	return i18n.Languages()
}

// Effective returns lang when herrscher translates into it, and English otherwise.
func Effective(lang i18n.Language) i18n.Language {
	return i18n.Resolve(lang)
}

// Named returns the supported language whose tag is name, and false when none is.
func Named(name string) (i18n.Language, bool) {
	for _, lang := range Supported() {
		if lang.String() == name {
			return lang, true
		}
	}
	return 0, false
}

// Choices lists the values an operator may name for a language, in English: "en, fr or auto".
func Choices() string {
	values := Settings()
	last := len(values) - 1
	return strings.Join(values[:last], ", ") + " or " + values[last]
}
