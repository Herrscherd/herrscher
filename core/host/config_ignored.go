package host

import (
	"fmt"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	fallbackParam = "Fallback"

	fallbackUnsetKey messageKey = msgConfigFallbackUnset
	fallbackOffKey   messageKey = msgConfigFallbackOff
	fallbackAskKey   messageKey = msgConfigFallbackAsk
)

var errUnknownFallback = localized.NewSentinel(clitext.HostFaultConfigFallback, "no fallback is defined for this config value")

func fallbackKey(fallback config.Fallback) (messageKey, error) {
	switch fallback {
	case config.FallbackUnset:
		return fallbackUnsetKey, nil
	case config.FallbackOff:
		return fallbackOffKey, nil
	case config.FallbackAsk:
		return fallbackAskKey, nil
	}
	return "", fmt.Errorf("%w: %d", errUnknownFallback, int(fallback))
}

func warnIgnored(messages *hostMessages, warnings io.Writer, lang languageSource, key messageKey, ignored []config.IgnoredValue) error {
	for _, value := range ignored {
		fallback, err := fallbackKey(value.Fallback)
		if err != nil {
			return fmt.Errorf("%s: %w", value.Key, err)
		}
		warnLive(messages, warnings, lang, key, map[string]any{
			nameParam:     value.Key,
			valueParam:    value.Shown(),
			detailParam:   value.Reason,
			fallbackParam: messages.text(lang(), fallback, nil),
		})
	}
	return nil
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
