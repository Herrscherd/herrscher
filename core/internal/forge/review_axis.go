package forge

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrAxisUnknown reports a word that names none of the eight review axes.
	ErrAxisUnknown = errors.New("unknown review axis")
	// ErrAxisInvalid reports an axis count that is not a whole number, or an axis given twice.
	ErrAxisInvalid = errors.New("invalid review axis count")
)

// ReviewAxis is one of the eight axes a review is read along.
type ReviewAxis uint8

// The eight review axes, in the order they are read.
const (
	AxisCI ReviewAxis = iota + 1
	AxisArchitecture
	AxisPerformance
	AxisQuality
	AxisSecurity
	AxisBugs
	AxisComments
	AxisDocs
)

func reviewAxes() []ReviewAxis {
	return []ReviewAxis{AxisCI, AxisArchitecture, AxisPerformance, AxisQuality, AxisSecurity, AxisBugs, AxisComments, AxisDocs}
}

// MarshalText writes the wire word of the axis and refuses a value that is none of the eight.
func (a ReviewAxis) MarshalText() ([]byte, error) {
	word, ok := a.word()
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrAxisUnknown, uint8(a))
	}
	return []byte(word), nil
}

// UnmarshalText reads the wire word of an axis and refuses any other word.
func (a *ReviewAxis) UnmarshalText(text []byte) error {
	for _, candidate := range reviewAxes() {
		if word, _ := candidate.word(); word == string(text) {
			*a = candidate
			return nil
		}
	}
	return fmt.Errorf("%w: %q", ErrAxisUnknown, text)
}

// String returns the wire word of the axis.
func (a ReviewAxis) String() string {
	if word, ok := a.word(); ok {
		return word
	}
	return "unknown"
}

func (a ReviewAxis) word() (string, bool) {
	switch a {
	case AxisCI:
		return "ci", true
	case AxisArchitecture:
		return "architecture", true
	case AxisPerformance:
		return "performance", true
	case AxisQuality:
		return "quality", true
	case AxisSecurity:
		return "security", true
	case AxisBugs:
		return "bugs", true
	case AxisComments:
		return "comments", true
	case AxisDocs:
		return "docs", true
	}
	return "", false
}

// AxisRemarks is how many remarks a review made along one axis.
type AxisRemarks struct {
	Axis    ReviewAxis `json:"axis"`
	Remarks int        `json:"remarks"`
}

// AxisError names the word of a malformed axis list that refused the list, with its cause.
type AxisError struct {
	Word  string
	Cause error
}

func (e *AxisError) Error() string {
	return e.Cause.Error() + ": " + e.Word
}

// Unwrap returns the cause of the refusal.
func (e *AxisError) Unwrap() error {
	return e.Cause
}

// ParseAxes reads a list such as "bugs=1,quality=2" into the remarks of each axis named in it, in
// the order the axes are read. An empty list names no axis and yields none: an axis left out is
// not counted as zero remarks.
func ParseAxes(text string) ([]AxisRemarks, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	counts := make(map[ReviewAxis]int)
	for _, part := range strings.Split(text, ",") {
		word, count, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found {
			return nil, &AxisError{Word: part, Cause: ErrAxisInvalid}
		}
		var axis ReviewAxis
		if err := axis.UnmarshalText([]byte(strings.TrimSpace(word))); err != nil {
			return nil, &AxisError{Word: strings.TrimSpace(word), Cause: ErrAxisUnknown}
		}
		remarks, err := strconv.Atoi(strings.TrimSpace(count))
		if _, twice := counts[axis]; err != nil || remarks < 0 || twice {
			return nil, &AxisError{Word: strings.TrimSpace(part), Cause: ErrAxisInvalid}
		}
		counts[axis] = remarks
	}
	axes := make([]AxisRemarks, 0, len(counts))
	for _, axis := range reviewAxes() {
		if remarks, given := counts[axis]; given {
			axes = append(axes, AxisRemarks{Axis: axis, Remarks: remarks})
		}
	}
	return axes, nil
}

// TotalRemarks sums the remarks of every axis.
func TotalRemarks(axes []AxisRemarks) int {
	total := 0
	for _, axis := range axes {
		total += axis.Remarks
	}
	return total
}
