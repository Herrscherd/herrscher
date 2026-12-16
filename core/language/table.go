package language

import (
	"errors"
	"fmt"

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
