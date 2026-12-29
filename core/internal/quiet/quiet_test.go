package quiet_test

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

type lunchBreak struct{}

func (lunchBreak) Contains(instant time.Time) bool { return instant.Hour() == 12 }

func (lunchBreak) UntilEnd(instant time.Time) time.Duration {
	return time.Date(instant.Year(), instant.Month(), instant.Day(), 13, 0, 0, 0, instant.Location()).Sub(instant)
}

func gateAt(hour, minute int, after func(time.Duration, func())) quiet.Gate {
	return quiet.New(quiet.Needs{
		Hours: func() quiet.Hours { return lunchBreak{} },
		Now:   func() time.Time { return time.Date(2026, 12, 25, hour, minute, 0, 0, time.UTC) },
		After: after,
	})
}

func fallback() contracts.Notice { return contracts.Notice{Code: contracts.CodeAccountFallback} }

func TestTheNoticesTheOperatorMustActOnPassDuringTheQuietHours(t *testing.T) {
	gate := gateAt(12, 0, nil)
	for _, code := range []contracts.Code{contracts.CodeMCPSignInRequired, contracts.CodeConnectorSignIn, contracts.CodeConnectorSignInOAuth, contracts.CodeConnectorSignInLinkStays, contracts.CodeConnectorReconnect} {
		if gate.Holds(contracts.Notice{Code: code}, false) {
			t.Fatalf("code %v is held in the quiet hours, but the operator must act on it now", code)
		}
	}
}

func TestTheQuietHoursHoldTheOtherNoticesAndNeverAnAgreement(t *testing.T) {
	gate := gateAt(12, 0, nil)
	if !gate.Active() || !gate.Holds(fallback(), false) {
		t.Fatal("an account notice is not held in the quiet hours")
	}
	if gate.Holds(fallback(), true) {
		t.Fatal("an agreement is held in the quiet hours, but an agreement never waits")
	}
}

func TestOutsideTheQuietHoursNothingIsHeld(t *testing.T) {
	if gate := gateAt(15, 0, nil); gate.Active() || gate.Holds(fallback(), false) {
		t.Fatal("a notice is held outside the quiet hours")
	}
}

func TestOnlyAnEventThatCarriesANoticeIsHeld(t *testing.T) {
	gate := gateAt(12, 0, nil)
	if !gate.HoldsEvent(contracts.Event{Body: contracts.StatusNoticeEvent{Notice: fallback()}}) {
		t.Fatal("an event carrying a notice is not held in the quiet hours")
	}
	if gate.HoldsEvent(contracts.Event{Body: contracts.ChunkEvent{Text: "answer"}}) {
		t.Fatal("an event without a notice is held in the quiet hours")
	}
}

func TestTheReleaseIsArmedForTheEndOfTheQuietHours(t *testing.T) {
	var delay time.Duration
	released := false
	gate := gateAt(12, 20, func(wait time.Duration, run func()) {
		delay = wait
		run()
	})
	gate.Arm(func() { released = true })
	if delay != 40*time.Minute || !released {
		t.Fatalf("release armed in %v (run: %v), want 40m", delay, released)
	}
}

func TestTheZeroGateHoldsNothing(t *testing.T) {
	var gate quiet.Gate
	gate.Arm(func() { t.Fatal("a release ran on a gate without quiet hours") })
	if gate.Active() || gate.Holds(fallback(), false) {
		t.Fatal("a gate without quiet hours holds a notice")
	}
}
