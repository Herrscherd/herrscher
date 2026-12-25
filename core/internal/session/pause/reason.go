// Package pause names why a session is halted.
package pause

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

var errUnknownReason = errors.New("unknown pause reason")

// Reason is why a session is halted. The zero value means the session is not paused.
type Reason uint8

// Each reason names the cap that tripped, or WorkdirGone for a session whose folder is missing.
const (
	Cost Reason = iota + 1
	Tokens
	CohortCost
	CohortTokens
	WorkdirGone
	DayCost
)

// Reasons lists every pause reason, in the order of their values.
func Reasons() []Reason {
	return []Reason{Cost, Tokens, CohortCost, CohortTokens, WorkdirGone, DayCost}
}

// String is the text form stored in the state file and shown to the operator.
func (r Reason) String() string {
	switch r {
	case 0:
		return ""
	case Cost:
		return "cost"
	case Tokens:
		return "tokens"
	case CohortCost:
		return "cohort_cost"
	case CohortTokens:
		return "cohort_tokens"
	case WorkdirGone:
		return "workdir_missing"
	case DayCost:
		return "day_cost"
	}
	return "pause(" + strconv.Itoa(int(r)) + ")"
}

// Parse reads the text form of a pause reason; the empty text is the zero value.
func Parse(text string) (Reason, error) {
	if text == "" {
		return 0, nil
	}
	for _, reason := range Reasons() {
		if reason.String() == text {
			return reason, nil
		}
	}
	return 0, fmt.Errorf("%w: %q", errUnknownReason, text)
}

// MarshalText writes the text form of the reason.
func (r Reason) MarshalText() ([]byte, error) {
	if r != 0 && !slices.Contains(Reasons(), r) {
		return nil, fmt.Errorf("%w: %d", errUnknownReason, uint8(r))
	}
	return []byte(r.String()), nil
}

// UnmarshalText reads the text form written by MarshalText.
func (r *Reason) UnmarshalText(text []byte) error {
	parsed, err := Parse(string(text))
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}
