package host

import (
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/localized"
)

var errSeedTimeoutAboveCap = errors.New("seed timeout above the cap")

// EnvSeedTimeout overrides the default cap on a one-shot seed turn for every
// seed that does not name its own.
const EnvSeedTimeout = "HERRSCHER_SEED_TIMEOUT"

func resolveSeedTimeout(raw string, getenv func(string) string, messages *hostMessages) (time.Duration, error) {
	source, value := "--timeout", raw
	if value == "" {
		source, value = EnvSeedTimeout, getenv(EnvSeedTimeout)
	}
	if value == "" {
		return 0, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, &invalidDurationError{Source: source, Value: value}
	}
	if duration <= 0 {
		return 0, &nonPositiveDurationError{Source: source, Duration: duration}
	}
	if duration > seedMaxTurnTimeout {
		return 0, wrapHost(messages, errSeedTimeoutAboveCap, msgSeedTimeoutAboveCap, localized.Params{sourceParam: source, valueParam: value, "Max": seedMaxTurnTimeout.String()})
	}
	return duration, nil
}
