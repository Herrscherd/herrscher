// Package duration reads the durations a person writes in a flag or in a variable.
package duration

import (
	"fmt"
	"time"
)

// UnreadableError refuses a value that is not a duration.
type UnreadableError struct {
	Source string
	Value  string
}

func (e *UnreadableError) Error() string {
	return fmt.Sprintf("%s %q is not a duration (try 90s or 30m)", e.Source, e.Value)
}

// NotPositiveError refuses a duration that is zero or below.
type NotPositiveError struct {
	Source   string
	Duration time.Duration
}

func (e *NotPositiveError) Error() string {
	return fmt.Sprintf("%s must be positive, got %s", e.Source, e.Duration)
}

// OutOfRangeError refuses a duration outside the bounds its source allows.
type OutOfRangeError struct {
	Source   string
	Duration time.Duration
	Min      time.Duration
	Max      time.Duration
}

func (e *OutOfRangeError) Error() string {
	return fmt.Sprintf("%s must be between %s and %s, got %s", e.Source, e.Min, e.Max, e.Duration)
}

// Positive reads the duration that source gives, and refuses one that is not above zero.
func Positive(source, value string) (time.Duration, error) {
	read, err := time.ParseDuration(value)
	if err != nil {
		return 0, &UnreadableError{Source: source, Value: value}
	}
	if read <= 0 {
		return 0, &NotPositiveError{Source: source, Duration: read}
	}
	return read, nil
}

// Within reads the duration that source gives, and refuses one outside the bounds.
func Within(source, value string, shortest, longest time.Duration) (time.Duration, error) {
	read, err := Positive(source, value)
	if err != nil {
		return 0, err
	}
	if read < shortest || read > longest {
		return 0, &OutOfRangeError{Source: source, Duration: read, Min: shortest, Max: longest}
	}
	return read, nil
}
