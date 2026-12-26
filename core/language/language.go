// Package language resolves the language the operator, a client and the plugins use.
package language

import (
	"log/slog"
	"os"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// EnvVar names the environment variable that carries the resolved language to plugins.
const EnvVar = "HERRSCHER_LANG"

// Source is one place a language may be read from, in priority order.
type Source struct {
	Origin string
	Value  string
	Quiet  bool
}

// Pick returns the first source naming a supported language, English when none does. It warns once about the first ignored value unless its source is Quiet.
func Pick(log *slog.Logger, sources ...Source) i18n.Language {
	warned := false
	for _, source := range sources {
		if source.Value == "" {
			continue
		}
		lang, err := i18n.ParseLanguage(source.Value)
		if err == nil {
			return lang
		}
		if !source.Quiet && !warned {
			log.Warn("language ignored, it names no supported language", "source", source.Origin, "value", source.Value)
			warned = true
		}
	}
	return i18n.English
}

// Operator resolves the operator language from HERRSCHER_LANG, then config.json, and warns once about an ignored value.
func Operator(log *slog.Logger, configured string) i18n.Language {
	return OperatorSetting(log, "", configured)
}

// OperatorSetting resolves the operator language from HERRSCHER_LANG, then the language set live with /set lang, then config.json.
func OperatorSetting(log *slog.Logger, stored, configured string) i18n.Language {
	return Pick(
		log,
		Source{Origin: EnvVar, Value: os.Getenv(EnvVar)},
		Source{Origin: "operator setting", Value: stored, Quiet: true},
		Source{Origin: "config.json language", Value: configured},
	)
}

// Client resolves a client language from HERRSCHER_LANG, then config.json, then LANG without warning.
func Client(log *slog.Logger, configured string) i18n.Language {
	return Pick(
		log,
		Source{Origin: EnvVar, Value: os.Getenv(EnvVar)},
		Source{Origin: "config.json language", Value: configured},
		Source{Origin: "LANG", Value: os.Getenv("LANG"), Quiet: true},
	)
}

// Languages holds the operator language, the operator default it falls back to, and the client language of one process.
type Languages struct {
	Operator i18n.Language
	Default  i18n.Language
	Client   i18n.Language
}

// Resolve resolves the languages once, and warns about an ignored value only through Operator.
func Resolve(log *slog.Logger, configured, stored string) Languages {
	return Languages{
		Operator: OperatorSetting(log, stored, configured),
		Default:  Operator(slog.New(slog.DiscardHandler), configured),
		Client:   ForClient(configured),
	}
}

// ForClient resolves the language of a client rendering text in this process, without warning.
func ForClient(configured string) i18n.Language {
	return Client(slog.New(slog.DiscardHandler), configured)
}

// Explicit reports whether config.json or HERRSCHER_LANG names a supported language.
func Explicit(configured string) bool {
	return supported(configured) || supported(os.Getenv(EnvVar))
}

func supported(value string) bool {
	if value == "" {
		return false
	}
	_, err := i18n.ParseLanguage(value)
	return err == nil
}

// Export publishes lang in HERRSCHER_LANG so that plugins read the same language.
func Export(lang i18n.Language) error {
	return os.Setenv(EnvVar, lang.String())
}

// Auto is the language setting value that follows the operator language.
const Auto = "auto"

// Tags lists the BCP 47 tag of each supported language, English first.
func Tags() []string {
	langs := Supported()
	tags := make([]string, 0, len(langs))
	for _, lang := range langs {
		tags = append(tags, lang.String())
	}
	return tags
}

// Setting returns the language setting a config.json value stands for: auto when it is unset or auto, the tag of the language it names otherwise. It returns "" when the value names neither.
func Setting(configured string) string {
	if configured == "" || configured == Auto {
		return Auto
	}
	lang, err := i18n.ParseLanguage(configured)
	if err != nil {
		return ""
	}
	return lang.String()
}

// Settings lists the values a language setting takes: each supported language, then auto.
func Settings() []string {
	return append(Tags(), Auto)
}
