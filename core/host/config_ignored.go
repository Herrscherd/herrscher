package host

import (
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
)

const fallbackParam = "Fallback"

func warnIgnoredConfig(messages *hostMessages, warnings io.Writer, lang languageSource, ignored []config.IgnoredValue) {
	for _, value := range ignored {
		warnLive(messages, warnings, lang, "warn.config_ignored", map[string]any{
			nameParam:     value.Key,
			valueParam:    value.Shown(),
			reasonParam:   value.Reason.Error(),
			fallbackParam: messages.text(lang(), "config.fallback."+value.Fallback.String(), nil),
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
