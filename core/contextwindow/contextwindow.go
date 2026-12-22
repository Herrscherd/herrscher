// Package contextwindow answers how many tokens a vendor's context window holds.
package contextwindow

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	fallback = 200_000
	envLimit = "HERRSCHER_CONTEXT_LIMIT"
)

var errInvalidOverride = errors.New("not a positive integer")

func parseOverride(raw string) (int, error) {
	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		return 0, errInvalidOverride
	}
	return limit, nil
}

// CheckOverride reports why a raw HERRSCHER_CONTEXT_LIMIT value cannot be used, nil when it is empty or valid.
func CheckOverride(raw string) error {
	if raw == "" {
		return nil
	}
	if _, err := parseOverride(raw); err != nil {
		return fmt.Errorf("%q: %w", raw, err)
	}
	return nil
}

// Limits is the set of window sizes one process answers with: the environment
// override, then the per-vendor table of config.json, then the window of the model.
// The zero value answers with the window of the model alone.
type Limits struct {
	override  int
	perVendor map[string]int
}

// NewLimits builds the window sizes from the raw HERRSCHER_CONTEXT_LIMIT value and
// the contextLimits table. An empty or invalid environment value is ignored, as
// CheckOverride reports it; the table is validated when config.json is loaded.
func NewLimits(envRaw string, perVendor map[string]int) Limits {
	limits := Limits{perVendor: make(map[string]int, len(perVendor))}
	if envRaw != "" {
		if n, err := parseOverride(envRaw); err == nil {
			limits.override = n
		}
	}
	for vendor, size := range perVendor {
		limits.perVendor[strings.ToLower(vendor)] = size
	}
	return limits
}

// LimitFor returns the context window size of a session: the environment override
// and the per-vendor table win, then the window of its model, then Fallback when the
// window of the model is not known.
func (l Limits) LimitFor(vendor string, modelWindow int) int {
	if l.override > 0 {
		return l.override
	}
	if size, ok := l.perVendor[strings.ToLower(vendor)]; ok {
		return size
	}
	if modelWindow > 0 {
		return modelWindow
	}
	return fallback
}

// Fallback is the window size assumed for a model whose own is not known.
func Fallback() int { return fallback }

// EnvVar names the environment variable that overrides the window size.
func EnvVar() string { return envLimit }
