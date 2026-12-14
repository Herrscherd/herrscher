package clitext

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/language"
)

type callerLanguageKey struct{}

// WithCallerLanguage carries the language of the client that sent a command
// along its context. A tag that names no supported language leaves ctx unchanged.
func WithCallerLanguage(ctx context.Context, tag string) context.Context {
	lang, err := language.Parse(tag)
	if err != nil {
		return ctx
	}
	return context.WithValue(ctx, callerLanguageKey{}, lang)
}

// CallerLanguage returns the language of the client that sent the command in
// ctx, or fallback when the command came without one.
func CallerLanguage(ctx context.Context, fallback func() i18n.Language) i18n.Language {
	if lang, ok := ctx.Value(callerLanguageKey{}).(i18n.Language); ok {
		return lang
	}
	return fallback()
}
