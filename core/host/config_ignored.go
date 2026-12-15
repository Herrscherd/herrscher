package host

import (
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
)

const (
	fallbackParam = "Fallback"

	fallbackUnsetKey clitext.Key = "config.fallback.unset"
	fallbackOffKey   clitext.Key = "config.fallback.off"
	fallbackAskKey   clitext.Key = "config.fallback.ask"
)

func fallbackKey(fallback config.Fallback) clitext.Key {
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

func warnIgnored(messages *hostMessages, warnings io.Writer, lang languageSource, key clitext.Key, ignored []config.IgnoredValue) {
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
