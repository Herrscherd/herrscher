package main

import (
	"embed"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/localized"
)

//go:embed locales
var locales embed.FS

type msgKey = localized.Key

type params = localized.Params

type catalogue = localized.Catalogue

type translator = localized.Translator

func loadCatalogue() catalogue {
	return localized.LoadCatalogue(locales, paramsOf)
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
