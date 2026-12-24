package approval

import "strconv"

// Setting names an approval setting of the daemon.
type Setting string

// The settings that refuse a value.
const (
	SettingWait        Setting = "wait"
	SettingSessionCost Setting = "session cost"
	SettingDayCost     Setting = "day cost"
	SettingSwitch      Setting = "switch"
	SettingLearned     Setting = "learned skills"
	SettingQuietTime   Setting = "quiet time"
	SettingReminder    Setting = "reminder"
)

// SettingError refuses a value that a setting does not accept.
type SettingError struct {
	Setting Setting
	Value   string
	Cause   error
}

func (e *SettingError) Error() string {
	text := "invalid " + string(e.Setting) + " " + strconv.Quote(e.Value)
	if e.Cause == nil {
		return text
	}
	return text + ": " + e.Cause.Error()
}

func (e *SettingError) Unwrap() error { return e.Cause }
