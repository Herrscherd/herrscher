package host

import (
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
)

func fallbackKey(fallback config.Fallback) (clitext.Key, bool) {
	switch fallback {
	case config.FallbackUnset:
		return clitext.WarnConfigFallbackUnset, true
	case config.FallbackOff:
		return clitext.WarnConfigFallbackOff, true
	case config.FallbackAsk:
		return clitext.WarnConfigFallbackAsk, true
	}
	return "", false
}

func fallbackText(messages *clitext.Messages, lang i18n.Language, fallback config.Fallback) string {
	key, named := fallbackKey(fallback)
	if !named {
		return fallback.String()
	}
	return messages.For(lang).Text(key, nil)
}

func warnIgnored(messages *clitext.Messages, warnings io.Writer, lang languageSource, key clitext.Key, ignored []config.IgnoredValue) {
	for _, value := range ignored {
		warnLiveCaused(messages, warnings, lang, value.Reason, key, map[string]any{
			clitext.ParamName:     value.Key,
			clitext.ParamValue:    value.Shown(),
			clitext.ParamFallback: fallbackText(messages, lang(), value.Fallback),
		})
	}
}

func ignoredConfigFacts(ignored []config.IgnoredValue) []health.ConfigValue {
	facts := make([]health.ConfigValue, 0, len(ignored))
	for _, value := range ignored {
		facts = append(facts, health.ConfigValue{Key: value.Key, Value: value.Shown(), Reason: value.Reason.Error(), Fallback: value.Fallback.String()})
	}
	return facts
}

func configProbes(inputs healthInputs) []health.Probe {
	if len(inputs.configIgnored) == 0 {
		return nil
	}
	return []health.Probe{{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceConfig, Facts: health.Facts{ConfigIgnored: inputs.configIgnored}},
		Run:   reportRun(contracts.ProbeReport{State: contracts.HealthDegraded}),
	}}
}
