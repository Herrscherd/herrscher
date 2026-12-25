package approval

import (
	"errors"
	"testing"
	"time"
)

func assertRefused(t *testing.T, err error, setting Setting) {
	t.Helper()
	var refused *SettingError
	if !errors.As(err, &refused) || refused.Setting != setting {
		t.Fatalf("got %v, want the %s refused", err, setting)
	}
}

func TestASettingTakesItsBoundsAndRefusesWhatIsBeyond(t *testing.T) {
	wait := func(raw string) error { _, err := ParseWait(raw); return err }
	reminder := func(raw string) error { _, err := ParseReminder(raw); return err }
	session := func(raw string) error { _, err := ParseSessionCost(raw); return err }
	day := func(raw string) error { _, err := ParseDayCost(raw); return err }
	toggle := func(raw string) error { _, err := ParseSwitch(raw); return err }
	for _, scene := range []struct {
		setting Setting
		parse   func(string) error
		taken   []string
		refused []string
	}{
		{SettingWait, wait, []string{MinWait.String(), MaxWait.String()}, []string{"59s", (MaxWait + time.Second).String(), "soon"}},
		{SettingReminder, reminder, []string{"0", MinReminder.String(), MaxWait.String()}, []string{"9s", (MaxWait + time.Second).String(), "-1m"}},
		{SettingSessionCost, session, []string{"0", "1000"}, []string{"-1", "1000.01", "NaN", "much"}},
		{SettingDayCost, day, []string{"0", "10000"}, []string{"-1", "10000.01", "NaN", "Inf"}},
		{SettingSwitch, toggle, []string{SwitchOn, SwitchOff}, []string{"", "ON", "yes"}},
	} {
		for _, raw := range scene.taken {
			if err := scene.parse(raw); err != nil {
				t.Fatalf("%s %q is refused: %v", scene.setting, raw, err)
			}
		}
		for _, raw := range scene.refused {
			assertRefused(t, scene.parse(raw), scene.setting)
		}
	}
}

func TestEveryAnswerPathGivesUpBeforeTheHookIsKilled(t *testing.T) {
	if MaxWait >= BridgeAnswerWait || BridgeAnswerWait >= HookAnswerWait || HookAnswerWait >= HookWait {
		t.Fatalf("waits out of order: desk %v, bridge %v, hook answer %v, hook %v", MaxWait, BridgeAnswerWait, HookAnswerWait, HookWait)
	}
}

func TestNoStoredModeMeansTheAskingMode(t *testing.T) {
	if got := (ExecutionDefaults{}).ModeInForce(); got != ModeAsk.String() {
		t.Fatalf("no mode runs as %q, want %q", got, ModeAsk)
	}
	if got := (ExecutionDefaults{Mode: ModeStrict.String()}).ModeInForce(); got != ModeStrict.String() {
		t.Fatalf("a strict mode runs as %q", got)
	}
}
