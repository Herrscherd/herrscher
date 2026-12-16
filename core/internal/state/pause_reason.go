package state

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

var errUnknownPauseReason = errors.New("unknown pause reason")

// PauseReason is why a session is halted. The zero value means the session is not paused.
type PauseReason uint8

// Each reason names the cap that tripped, or PausedWorkdirGone for a session whose folder is missing.
const (
	PausedCost PauseReason = iota + 1
	PausedTokens
	PausedCohortCost
	PausedCohortTokens
	PausedWorkdirGone
	PausedDayCost
)

// PauseReasons lists every pause reason, in the order of their values.
func PauseReasons() []PauseReason {
	return []PauseReason{PausedCost, PausedTokens, PausedCohortCost, PausedCohortTokens, PausedWorkdirGone, PausedDayCost}
}

// String is the text form stored in the state file and shown to the operator.
func (r PauseReason) String() string {
	switch r {
	case 0:
		return ""
	case PausedCost:
		return "cost"
	case PausedTokens:
		return "tokens"
	case PausedCohortCost:
		return "cohort_cost"
	case PausedCohortTokens:
		return "cohort_tokens"
	case PausedWorkdirGone:
		return "workdir_missing"
	case PausedDayCost:
		return "day_cost"
	}
	return "pause(" + strconv.Itoa(int(r)) + ")"
}

// ParsePauseReason reads the text form of a pause reason; the empty text is the zero value.
func ParsePauseReason(text string) (PauseReason, error) {
	if text == "" {
		return 0, nil
	}
	for _, reason := range PauseReasons() {
		if reason.String() == text {
			return reason, nil
		}
	}
	return 0, fmt.Errorf("%w: %q", errUnknownPauseReason, text)
}

// MarshalText writes the text form of the reason.
func (r PauseReason) MarshalText() ([]byte, error) {
	if r != 0 && !slices.Contains(PauseReasons(), r) {
		return nil, fmt.Errorf("%w: %d", errUnknownPauseReason, uint8(r))
	}
	return []byte(r.String()), nil
}

// UnmarshalText reads the text form written by MarshalText.
func (r *PauseReason) UnmarshalText(text []byte) error {
	parsed, err := ParsePauseReason(string(text))
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}
