package approval

import (
	"math"
	"strconv"
	"time"
)

const (
	// SwitchOn is the word that turns a daemon-wide switch on.
	SwitchOn = "on"
	// SwitchOff is the word that turns a daemon-wide switch off.
	SwitchOff = "off"
)

const (
	// MaxSessionCost is the largest default session cost cap the daemon accepts.
	MaxSessionCost = 1000.0
	// MaxDayCost is the largest daemon-wide spend cap over a rolling day the daemon accepts.
	MaxDayCost = 10000.0
)

// ExecutionDefaults holds the daemon-wide approval wait, approval mode, session cost cap, day cost cap, sub-agent switch and subscription switch applied to sessions that do not set their own. A zero DayCost means no day cap, an empty Mode the asking mode, and an empty LearnedSkills the choice of the plugin.
type ExecutionDefaults struct {
	ApprovalWait  time.Duration
	Mode          string
	SessionCost   float64
	DayCost       float64
	Subagents     bool
	Subscriptions bool
	LearnedSkills string
}

// ModeInForce is the mode a session runs under when it sets none.
func (d ExecutionDefaults) ModeInForce() string {
	if d.Mode == "" {
		return ModeAsk.String()
	}
	return d.Mode
}

// ParseWait reads an answer wait between MinWait and MaxWait.
func ParseWait(raw string) (time.Duration, error) {
	wait, err := time.ParseDuration(raw)
	if err != nil || wait < MinWait || wait > MaxWait {
		return 0, &SettingError{Setting: SettingWait, Value: raw, Cause: err}
	}
	return wait, nil
}

// ParseSessionCost reads a default session cost cap, up to MaxSessionCost.
func ParseSessionCost(raw string) (float64, error) {
	return parseCost(SettingSessionCost, raw, MaxSessionCost)
}

// ParseDayCost reads a daemon-wide day cost cap, up to MaxDayCost.
func ParseDayCost(raw string) (float64, error) {
	return parseCost(SettingDayCost, raw, MaxDayCost)
}

func parseCost(setting Setting, raw string, ceiling float64) (float64, error) {
	cost, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(cost) || cost < 0 || cost > ceiling {
		return 0, &SettingError{Setting: setting, Value: raw, Cause: err}
	}
	return cost, nil
}

// ParseSwitch reads SwitchOn or SwitchOff.
func ParseSwitch(raw string) (bool, error) {
	switch raw {
	case SwitchOn:
		return true, nil
	case SwitchOff:
		return false, nil
	}
	return false, &SettingError{Setting: SettingSwitch, Value: raw}
}
