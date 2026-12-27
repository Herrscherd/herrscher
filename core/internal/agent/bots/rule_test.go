package bots

import (
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestParseSwitchAdmitsOnAndOffOnly(t *testing.T) {
	on, err := ParseSwitch("active", "on")
	if err != nil || !on {
		t.Fatalf("on = %v, %v", on, err)
	}
	off, err := ParseSwitch("active", "off")
	if err != nil || off {
		t.Fatalf("off = %v, %v", off, err)
	}
	_, err = ParseSwitch("active", "maybe")
	value, refused := errors.AsType[*ValueError](err)
	if !refused || value.Value != "maybe" || !slices.Equal(value.Admitted, SwitchNames()) {
		t.Fatalf("maybe = %v", err)
	}
}

func TestParseTriggersAcceptsEmptyAndRefusesUnknown(t *testing.T) {
	none, err := ParseTriggers("answers-to", "")
	if err != nil || none != (Triggers{}) {
		t.Fatalf("empty = %+v, %v", none, err)
	}
	some, err := ParseTriggers("answers-to", "mentions, private")
	if err != nil || !slices.Equal(some.Names(), []string{"mentions", "private"}) {
		t.Fatalf("some = %+v, %v", some, err)
	}
	_, err = ParseTriggers("answers-to", "mentions,shouts")
	if _, refused := errors.AsType[*ValueError](err); !refused {
		t.Fatalf("shouts = %v", err)
	}
}

func TestParseLimitRefusesNegativeAndText(t *testing.T) {
	zero, err := ParseLimit("hourly", "0")
	if err != nil || zero != 0 {
		t.Fatalf("zero = %d, %v", zero, err)
	}
	for _, text := range []string{"-1", "many", ""} {
		if _, err := ParseLimit("hourly", text); err == nil {
			t.Fatalf("%q accepted", text)
		}
	}
}

func TestDefaultRuleAnswersEverythingWithoutLimits(t *testing.T) {
	rule := DefaultRule()
	if !rule.Active || rule.Hourly != 0 || rule.PerMinute != 0 {
		t.Fatalf("default = %+v", rule)
	}
	if rule.Ignores() != (contracts.BotTriggers{}) {
		t.Fatalf("default ignores %+v", rule.Ignores())
	}
}

func TestIgnoresIsTheComplementOfAnswersTo(t *testing.T) {
	rule := Rule{Active: true, AnswersTo: Triggers{Replies: true}}
	want := contracts.BotTriggers{Mentions: true, Private: true}
	if got := rule.Ignores(); got != want {
		t.Fatalf("ignores = %+v, want %+v", got, want)
	}
}

func TestRuleRoundTripsThroughItsFile(t *testing.T) {
	rule := Rule{Active: false, AnswersTo: Triggers{Mentions: true, Private: true}, Hourly: 5, PerMinute: 2}
	text, err := rule.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(text)
	if err != nil || back != rule {
		t.Fatalf("back = %+v, %v", back, err)
	}
}

func TestDecodeRefusesNegativeLimits(t *testing.T) {
	for _, text := range []string{`{"hourly":-1}`, `{"perMinute":-3}`} {
		if _, err := Decode([]byte(text)); !errors.Is(err, ErrNegativeLimit) {
			t.Fatalf("%s: err = %v", text, err)
		}
	}
}
