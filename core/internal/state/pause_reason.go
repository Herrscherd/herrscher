package state

import (
	"errors"
	"fmt"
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
	pauseReasonEnd
)

var pauseReasonTable = []struct {
	reason PauseReason
	text   string
}{
	{PausedCost, "cost"},
	{PausedTokens, "tokens"},
	{PausedCohortCost, "cohort_cost"},
	{PausedCohortTokens, "cohort_tokens"},
	{PausedWorkdirGone, "workdir_missing"},
}

// PauseReasons lists every pause reason, in the order of their values.
func PauseReasons() []PauseReason {
	reasons := make([]PauseReason, 0, len(pauseReasonTable))
	for _, row := range pauseReasonTable {
		reasons = append(reasons, row.reason)
	}
	return reasons
}

// String is the text form stored in the state file and shown to the operator.
func (r PauseReason) String() string {
	if r == 0 {
		return ""
	}
	for _, row := range pauseReasonTable {
		if row.reason == r {
			return row.text
		}
	}
	return "pause(" + strconv.Itoa(int(r)) + ")"
}

// ParsePauseReason reads the text form of a pause reason; the empty text is the zero value.
func ParsePauseReason(text string) (PauseReason, error) {
	if text == "" {
		return 0, nil
	}
	for _, row := range pauseReasonTable {
		if row.text == text {
			return row.reason, nil
		}
	}
	return 0, fmt.Errorf("%w: %q", errUnknownPauseReason, text)
}

// MarshalText writes the text form of the reason.
func (r PauseReason) MarshalText() ([]byte, error) {
	if _, err := ParsePauseReason(r.String()); err != nil {
		return nil, err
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
