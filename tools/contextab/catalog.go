package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

//go:embed locales
var locales embed.FS

type msgKey string

type params map[string]any

var (
	errUndeclaredKey  = errors.New("contextab: message key not declared")
	errParamsMismatch = errors.New("contextab: message params do not match the key")
	errLocales        = errors.New("contextab locales")
)

type catalogue struct {
	cat *i18n.Catalog
	err error
}

func loadCatalogue() catalogue {
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		return catalogue{err: fmt.Errorf("%w: %w", errLocales, err)}
	}
	cat, err := i18n.NewCatalog(nil, sub)
	if err != nil {
		return catalogue{err: fmt.Errorf("%w: %w", errLocales, err)}
	}
	return catalogue{cat: cat}
}

func (c catalogue) text(lang i18n.Language, key msgKey, args params) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	if !c.cat.Has(string(key)) {
		return "", fmt.Errorf("%q: %w", key, errUndeclaredKey)
	}
	fields := paramsOf(key)
	if !namesExactly(fields, args) {
		detail := paramsDetail{key: key, declared: fields, given: slices.Sorted(maps.Keys(args))}
		return "", fmt.Errorf("%w: %w", errParamsMismatch, detail)
	}
	return c.cat.Message(lang, string(key), args)
}

type paramsDetail struct {
	key      msgKey
	declared []string
	given    []string
}

func (detail paramsDetail) Error() string {
	return fmt.Sprintf("%q takes %v, given %v", detail.key, detail.declared, detail.given)
}

func namesExactly(fields []string, args params) bool {
	if len(fields) != len(args) {
		return false
	}
	for name := range args {
		if !slices.Contains(fields, name) {
			return false
		}
	}
	return true
}

type translator struct {
	lang i18n.Language
	cat  catalogue
	err  error
}

func (c catalogue) For(lang i18n.Language) *translator {
	return &translator{lang: lang, cat: c, err: c.err}
}

func (t *translator) Text(key msgKey, args params) string {
	text, err := t.cat.text(t.lang, key, args)
	if err != nil {
		if t.err == nil {
			t.err = err
		}
		return string(key)
	}
	return text
}

func (t *translator) Err() error {
	return t.err
}

type messageError struct {
	key    msgKey
	params params
	cause  error
}

func (e messageError) Error() string {
	if e.cause == nil {
		return string(e.key)
	}
	return string(e.key) + ": " + e.cause.Error()
}

func (e messageError) Unwrap() error {
	return e.cause
}

func failureText(msgs catalogue, lang i18n.Language, err error) string {
	translator := msgs.For(lang)
	var parts []string
	for {
		known, ok := errors.AsType[messageError](err)
		if !ok {
			break
		}
		parts = append(parts, translator.Text(known.key, known.params))
		err = known.cause
	}
	if err != nil {
		parts = append(parts, translator.Text(msgErrSystem, nil), err.Error())
	}
	if len(parts) == 0 {
		parts = append(parts, translator.Text(msgErrSystem, nil))
	}
	if translator.Err() != nil {
		return string(msgErrSystem)
	}
	return strings.Join(parts, ": ")
}

func defaultLanguage(getenv func(string) string) i18n.Language {
	lang, ok := i18n.FromEnv(getenv)
	if !ok {
		return i18n.English
	}
	return lang
}
