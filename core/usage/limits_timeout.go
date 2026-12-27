package usage

import (
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/duration"
)

// EnvLimitsTimeout overrides how long a reading of an account's limits may take before
// it is reported failed.
const EnvLimitsTimeout = "HERRSCHER_LIMITS_TIMEOUT"

// LimitsTimeoutFrom reads EnvLimitsTimeout. Zero leaves the default, which an unusable value also does.
func LimitsTimeoutFrom(getenv func(string) string) time.Duration {
	value := getenv(EnvLimitsTimeout)
	if value == "" {
		return 0
	}
	timeout, err := duration.Within(EnvLimitsTimeout, value, MinLimitsTimeout, MaxLimitsTimeout)
	if err != nil {
		slog.Warn("usage: limits timeout ignored", "err", err)
		return 0
	}
	return timeout
}
