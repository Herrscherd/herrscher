package host

import (
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
)

const (
	fallbackParam = "Fallback"

	fallbackUnsetKey messageKey = msgConfigFallbackUnset
	fallbackOffKey   messageKey = msgConfigFallbackOff
	fallbackAskKey   messageKey = msgConfigFallbackAsk
)

func fallbackKey(fallback config.Fallback) messageKey {
	switch fallback {
	case config.FallbackUnset:
		return fallbackUnsetKey
	case config.FallbackOff:
		return fallbackOffKey
	case config.FallbackAsk:
		return fallbackAskKey
	}
	return fallbackUnsetKey
}

func warnIgnored(messages *hostMessages, warnings io.Writer, lang languageSource, key messageKey, ignored []config.IgnoredValue) {
	for _, value := range ignored {
		warnLive(messages, warnings, lang, key, map[string]any{
			nameParam:     value.Key,
			valueParam:    value.Shown(),
			detailParam:   value.Reason,
			fallbackParam: messages.text(lang(), fallbackKey(value.Fallback), nil),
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
