package oneshot

import (
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/duration"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

// EnvTimeout names the variable that overrides how long a one-shot turn may take.
const EnvTimeout = "HERRSCHER_SEED_TIMEOUT"

// MaxTimeout is the longest a caller may let a one-shot turn run.
const MaxTimeout = 30 * time.Minute

// JoinGrace is how long the parts of a one-shot turn have to stop once it is over.
const JoinGrace = 2 * time.Second

// ConsolidationTimeout is how long the memory of a one-shot turn may take to settle.
const ConsolidationTimeout = 60 * time.Second

const defaultTimeout = 120 * time.Second

// ParseTimeout reads how long a turn may take from the flag of the caller, else from the environment. Zero
// leaves the default.
func ParseTimeout(flag string, getenv func(string) string, messages *clitext.Messages) (time.Duration, error) {
	source, value := "--timeout", flag
	if value == "" {
		source, value = EnvTimeout, getenv(EnvTimeout)
	}
	if value == "" {
		return 0, nil
	}
	timeout, err := duration.Positive(source, value)
	if err != nil {
		return 0, err
	}
	if timeout > MaxTimeout {
		return 0, messages.CausedFailure(i18n.English, backlog.ErrTimeout, clitext.SeedTimeoutAboveCap, clitext.Params{clitext.ParamSource: source, clitext.ParamValue: value, "Max": MaxTimeout.String()})
	}
	return timeout, nil
}
