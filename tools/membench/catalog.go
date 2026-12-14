package main

import (
	"embed"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

//go:embed locales
var locales embed.FS

type msgKey = localized.Key

type params = localized.Params

type catalogue = localized.Catalogue

type translator = localized.Translator

func causeDetail(translator *translator, cause string) string {
	return translator.Text(msgDetailCause, nil) + cause
}

func loadCatalogue() catalogue {
	return localized.LoadCatalogue(locales, paramsOf)
}

type byteSize int64

const (
	kibibyte = 1 << 10
	mebibyte = 1 << 20
)

type byteSymbols struct {
	bytes, kibi, mebi string
}

func (size byteSize) Format(lang i18n.Language) any {
	return byteText(lang, size)
}

func byteText(lang i18n.Language, size byteSize) string {
	symbols := byteSymbolsOf(lang)
	value, unit := float64(size), symbols.bytes
	switch {
	case size >= mebibyte && size%mebibyte == 0:
		value, unit = float64(size/mebibyte), symbols.mebi
	case size >= kibibyte && size%kibibyte == 0:
		value, unit = float64(size/kibibyte), symbols.kibi
	}
	return clitext.FormatNumber(lang, value, 0) + " " + unit
}

func byteSymbolsOf(lang i18n.Language) byteSymbols {
	if lang == i18n.French {
		return byteSymbols{bytes: "o", kibi: "Kio", mebi: "Mio"}
	}
	return byteSymbols{bytes: "B", kibi: "KiB", mebi: "MiB"}
}
