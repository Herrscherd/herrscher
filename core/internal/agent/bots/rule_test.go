package bots

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-contracts/gateway"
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
	if rule.Ignores() != (gateway.BotTriggers{}) {
		t.Fatalf("default ignores %+v", rule.Ignores())
	}
}

func TestIgnoresIsTheComplementOfAnswersTo(t *testing.T) {
	rule := Rule{Active: true, AnswersTo: Triggers{Replies: true}}
	want := gateway.BotTriggers{Mentions: true, Private: true}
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

func TestTheAgentImageIsNotInheritedUnlessAskedFor(t *testing.T) {
	if DefaultRule().InheritImage {
		t.Fatal("a new bot rule inherits the agent image, want it off")
	}
	encoded, err := json.Marshal(Rule{InheritImage: true})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded)
	if err != nil || !decoded.InheritImage {
		t.Fatalf("decoded = %+v, %v, want the inherited image kept", decoded, err)
	}
}

func TestTheAgentNameIsNotInheritedUnlessAskedFor(t *testing.T) {
	if DefaultRule().InheritName {
		t.Fatal("a new bot rule inherits the agent name, want it off")
	}
	encoded, err := json.Marshal(Rule{InheritName: true})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded)
	if err != nil || !decoded.InheritName {
		t.Fatalf("decoded = %+v, %v, want the inherited name kept", decoded, err)
	}
}

func TestComposeActivityTextJoinsSetTextAndDesignation(t *testing.T) {
	cases := []struct {
		name, set, session, want string
	}{
		{name: "no session keeps the set text", set: "#dev", want: "#dev"},
		{name: "session alone", session: "Refonte du module", want: "Refonte du module"},
		{name: "set text then session", set: "#dev", session: "Refonte", want: "#dev · Refonte"},
		{name: "blank session is no session", set: "#dev", session: "  \t ", want: "#dev"},
		{name: "session name is joined on one line", session: "Refonte\n du  module", want: "Refonte du module"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ComposeActivityText(tc.set, tc.session); got != tc.want {
				t.Fatalf("ComposeActivityText(%q, %q) = %q, want %q", tc.set, tc.session, got, tc.want)
			}
		})
	}
}

func TestComposeActivityTextCutsAtMaxRunesWithEllipsis(t *testing.T) {
	long := strings.Repeat("é", MaxActivityTextRunes+1)
	got := ComposeActivityText("", long)
	if utf8.RuneCountInString(got) != MaxActivityTextRunes || !strings.HasSuffix(got, "…") {
		t.Fatalf("cut = %q (%d runes)", got, utf8.RuneCountInString(got))
	}
	if exact := strings.Repeat("a", MaxActivityTextRunes); ComposeActivityText("", exact) != exact {
		t.Fatalf("a text of exactly the maximum is cut")
	}
	cut := ComposeActivityText("", strings.Repeat("a", 126)+"  b")
	if strings.Contains(cut, " …") || strings.HasSuffix(cut, " …") {
		t.Fatalf("cut kept a space before the ellipsis: %q", cut)
	}
}

func TestShownTextFollowsTheSessionOnlyWhenTheRuleShowsIt(t *testing.T) {
	hidden := Rule{ActivityText: "#dev"}
	if got := hidden.ShownText("Refonte"); got != "#dev" {
		t.Fatalf("hidden session shows %q", got)
	}
	shown := Rule{ActivityText: "#dev", ShowSession: true}
	if got := shown.ShownText("Refonte"); got != "#dev · Refonte" {
		t.Fatalf("shown session = %q", got)
	}
	if got := shown.ShownText(""); got != "#dev" {
		t.Fatalf("no running session = %q", got)
	}
	if got := shown.Presence("Refonte").Text; got != "#dev · Refonte" {
		t.Fatalf("presence text = %q", got)
	}
}

func TestSessionNeedsActivityOnlyWhenShownWithoutActivity(t *testing.T) {
	if !(Rule{ShowSession: true}).SessionNeedsActivity() {
		t.Fatal("a shown session without activity is accepted")
	}
	if (Rule{ShowSession: true, Activity: "watching"}).SessionNeedsActivity() {
		t.Fatal("a shown session with activity is refused")
	}
	if (Rule{Activity: ""}).SessionNeedsActivity() {
		t.Fatal("a hidden session without activity is refused")
	}
}
