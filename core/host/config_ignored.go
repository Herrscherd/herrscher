package host

import (
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
)

const fallbackParam = "Fallback"

func fallbackKey(fallback config.Fallback) (messageKey, bool) {
	switch fallback {
	case config.FallbackUnset:
		return msgConfigFallbackUnset, true
	case config.FallbackOff:
		return msgConfigFallbackOff, true
	case config.FallbackAsk:
		return msgConfigFallbackAsk, true
	}
	return "", false
}

func fallbackText(messages *hostMessages, lang i18n.Language, fallback config.Fallback) string {
	key, named := fallbackKey(fallback)
	if !named {
		return fallback.String()
	}
	return messages.text(lang, key, nil)
}

func warnIgnored(messages *hostMessages, warnings io.Writer, lang languageSource, key messageKey, ignored []config.IgnoredValue) {
	for _, value := range ignored {
		warnLive(messages, warnings, lang, key, map[string]any{
			nameParam:     value.Key,
			valueParam:    value.Shown(),
			detailParam:   value.Reason,
			fallbackParam: fallbackText(messages, lang(), value.Fallback),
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
