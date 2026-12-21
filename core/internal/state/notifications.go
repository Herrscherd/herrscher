package state

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	errClockFormat = errors.New("clock time is not HH:MM")
	errClockRange  = errors.New("clock time is out of the day")
)

const (
	// DefaultApprovalRemind is how long an approval waits unanswered before its session's gateways are reminded once, when the operator set no delay.
	DefaultApprovalRemind = 2 * time.Minute
	// MinApprovalRemind is the shortest reminder delay the daemon accepts; zero disables the reminder.
	MinApprovalRemind = 10 * time.Second
	clockHours        = 24
	minutesPerHour    = 60
)

// ClockTime is a time of day in the host's zone, counted in minutes since midnight.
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
	if hour >= clockHours || minute >= minutesPerHour {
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

// QuietHours is the daily window during which the host holds the notices it would send to gateways. From and To are in the host's zone; a window that starts after it ends runs over midnight.
type QuietHours struct {
	From, To ClockTime
	Set      bool
}

// Contains reports whether instant falls in the window; an unset window contains nothing.
func (q QuietHours) Contains(instant time.Time) bool {
	if !q.Set {
		return false
	}
	minute := instant.Hour()*minutesPerHour + instant.Minute()
	if q.From < q.To {
		return minute >= int(q.From) && minute < int(q.To)
	}
	return minute >= int(q.From) || minute < int(q.To)
}

// Notifications holds the operator's do-not-disturb window and the approval reminder delay.
type Notifications struct {
	Quiet  QuietHours
	Remind time.Duration
}

// Notifications returns the notification settings as they stand now.
func (s *State) Notifications() Notifications {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notificationsLocked()
}

// ChangeNotifications computes the next settings from the current ones under the state lock and saves them only when they differ; a failed change or save leaves them as they were.
func (s *State) ChangeNotifications(change func(Notifications) (Notifications, error)) (Notifications, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.notificationsLocked()
	next, err := change(current)
	if err != nil {
		return Notifications{}, err
	}
	if next == current {
		return next, nil
	}
	previousFrom, previousTo, previousRemind := s.QuietFrom, s.QuietTo, s.ApprovalRemind
	s.QuietFrom, s.QuietTo = "", ""
	if next.Quiet.Set {
		s.QuietFrom, s.QuietTo = next.Quiet.From.String(), next.Quiet.To.String()
	}
	s.ApprovalRemind = next.Remind.String()
	err = s.saveOrRevertLocked(func() {
		s.QuietFrom, s.QuietTo, s.ApprovalRemind = previousFrom, previousTo, previousRemind
	})
	if err != nil {
		return Notifications{}, err
	}
	return next, nil
}

func (s *State) notificationsLocked() Notifications {
	return Notifications{Quiet: s.quietHoursLocked(), Remind: s.approvalRemindLocked()}
}

func (s *State) quietHoursLocked() QuietHours {
	if s.QuietFrom == "" || s.QuietTo == "" {
		return QuietHours{}
	}
	start, errStart := ParseClockTime(s.QuietFrom)
	end, errEnd := ParseClockTime(s.QuietTo)
	if errStart != nil || errEnd != nil || start == end {
		return QuietHours{}
	}
	return QuietHours{From: start, To: end, Set: true}
}

// ValidApprovalRemind reports whether remind is a reminder delay the daemon accepts: zero, which turns the reminder off, or a delay from MinApprovalRemind up to MaxApprovalWait.
func ValidApprovalRemind(remind time.Duration) bool {
	return remind == 0 || (remind >= MinApprovalRemind && remind <= MaxApprovalWait)
}

func (s *State) approvalRemindLocked() time.Duration {
	if s.ApprovalRemind == "" {
		return DefaultApprovalRemind
	}
	remind, err := time.ParseDuration(s.ApprovalRemind)
	if err != nil || !ValidApprovalRemind(remind) {
		return DefaultApprovalRemind
	}
	return remind
}
