package approval

import "time"

const (
	// DefaultReminder is how long a request waits unanswered before its gateways are reminded once, when the operator set no delay.
	DefaultReminder = 2 * time.Minute
	// MinReminder is the shortest reminder delay the daemon accepts, apart from zero, which turns the reminder off.
	MinReminder = 10 * time.Second
)

// Notifications holds the do-not-disturb window of the operator and the delay of the approval reminder.
type Notifications struct {
	Quiet  QuietHours
	Remind time.Duration
}

// ParseReminder reads a reminder delay: zero, or a delay from MinReminder up to MaxWait.
func ParseReminder(raw string) (time.Duration, error) {
	remind, err := time.ParseDuration(raw)
	if err != nil || remind != 0 && (remind < MinReminder || remind > MaxWait) {
		return 0, &SettingError{Setting: SettingReminder, Value: raw, Cause: err}
	}
	return remind, nil
}
