package approval

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	errClockFormat = errors.New("clock time is not HH:MM")
	errClockRange  = errors.New("clock time is out of the day")
	errEmptyWindow = errors.New("the window ends when it starts")
)

const (
	hoursPerDay    = 24
	minutesPerHour = 60
	minutesPerDay  = hoursPerDay * minutesPerHour
)

// ClockTime is a time of day in the zone of the host, counted in minutes since midnight.
type ClockTime int

// ParseClockTime reads a 24-hour HH:MM time of day.
func ParseClockTime(raw string) (ClockTime, error) {
	hours, minutes, ok := strings.Cut(raw, ":")
	if !ok {
		return 0, fmt.Errorf("%w: %q", errClockFormat, raw)
	}
	hour, okHour := twoDigits(hours)
	minute, okMinute := twoDigits(minutes)
	if !okHour || !okMinute {
		return 0, fmt.Errorf("%w: %q", errClockFormat, raw)
	}
	if hour >= hoursPerDay || minute >= minutesPerHour {
		return 0, fmt.Errorf("%w: %q", errClockRange, raw)
	}
	return ClockTime(hour*minutesPerHour + minute), nil
}

func twoDigits(raw string) (int, bool) {
	if len(raw) != 2 || !isDigit(raw[0]) || !isDigit(raw[1]) {
		return 0, false
	}
	return int(raw[0]-'0')*10 + int(raw[1]-'0'), true
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// String renders the time of day as HH:MM.
func (c ClockTime) String() string {
	return fmt.Sprintf("%02d:%02d", int(c)/minutesPerHour, int(c)%minutesPerHour)
}

func clockOf(instant time.Time) ClockTime {
	return ClockTime(instant.Hour()*minutesPerHour + instant.Minute())
}

// QuietHours is the daily window during which the host holds the notices it would send to gateways. From and To are in the zone of the host; a window that starts after it ends runs over midnight.
type QuietHours struct {
	From, To ClockTime
	Set      bool
}

// ParseQuietHours reads the window between two HH:MM times of day that differ.
func ParseQuietHours(rawFrom, rawTo string) (QuietHours, error) {
	from, err := ParseClockTime(rawFrom)
	if err != nil {
		return QuietHours{}, &SettingError{Setting: SettingQuietTime, Value: rawFrom, Cause: err}
	}
	until, err := ParseClockTime(rawTo)
	if err != nil {
		return QuietHours{}, &SettingError{Setting: SettingQuietTime, Value: rawTo, Cause: err}
	}
	if from == until {
		return QuietHours{}, &SettingError{Setting: SettingQuietTime, Value: rawTo, Cause: errEmptyWindow}
	}
	return QuietHours{From: from, To: until, Set: true}, nil
}

// Contains reports whether instant falls in the window; an unset window contains nothing.
func (q QuietHours) Contains(instant time.Time) bool {
	if !q.Set {
		return false
	}
	clock := clockOf(instant)
	if q.From < q.To {
		return clock >= q.From && clock < q.To
	}
	return clock >= q.From || clock < q.To
}

// UntilEnd is the time from instant to the next end of the window, a whole day when instant is that end.
func (q QuietHours) UntilEnd(instant time.Time) time.Duration {
	remaining := (int(q.To-clockOf(instant)) + minutesPerDay) % minutesPerDay
	if remaining == 0 {
		remaining = minutesPerDay
	}
	return time.Duration(remaining)*time.Minute - time.Duration(instant.Second())*time.Second - time.Duration(instant.Nanosecond())
}
