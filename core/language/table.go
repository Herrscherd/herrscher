package language

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const auto = "auto"

// Supported returns every language herrscher translates into, English first.
func Supported() []i18n.Language {
	return i18n.Languages()
}

// Effective returns lang when herrscher translates into it, and English otherwise.
func Effective(lang i18n.Language) i18n.Language {
	return i18n.Resolve(lang)
}

// ErrUnsupportedLang reports a tag or locale that names no language herrscher translates into.
var ErrUnsupportedLang = errors.New("language: unsupported tag")

// FromLocale returns the language a tag or a locale names, such as fr, FR, fr_FR or fr_FR.UTF-8, and wraps ErrUnsupportedLang when none does.
func FromLocale(locale string) (i18n.Language, error) {
	lang, err := i18n.ParseLanguage(locale)
	if err != nil {
		return 0, fmt.Errorf("%q: %w", locale, ErrUnsupportedLang)
	}
	return lang, nil
}

// Choices lists the values an operator may name for a language, in English: "en, fr or auto".
func Choices() string {
	tags := make([]string, 0, len(Supported())+1)
	for _, lang := range Supported() {
		tags = append(tags, lang.String())
	}
	tags = append(tags, auto)
	last := len(tags) - 1
	return strings.Join(tags[:last], ", ") + " or " + tags[last]
}
