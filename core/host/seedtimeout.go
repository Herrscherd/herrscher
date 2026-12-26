package host

import (
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"

	"github.com/Herrscherd/herrscher/core/localized"
)

// EnvSeedTimeout names the variable that overrides the default seed turn timeout.
const EnvSeedTimeout = "HERRSCHER_SEED_TIMEOUT"

func resolveSeedTimeout(raw string, getenv func(string) string, messages *clitext.Messages) (time.Duration, error) {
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
		return 0, messages.CausedFailure(i18n.English, backlog.ErrTimeout, clitext.SeedTimeoutAboveCap, localized.Params{clitext.ParamSource: source, clitext.ParamValue: value, "Max": seedMaxTurnTimeout.String()})
	}
	return duration, nil
}
