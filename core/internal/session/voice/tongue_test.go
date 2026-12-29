package voice

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheLanguageOfASessionComesFromItsChoiceThenItsOperator(t *testing.T) {
	cases := map[string]struct {
		chosen, operator func() i18n.Language
		written, spoken  i18n.Language
	}{
		"nobody":         {spoken: i18n.English},
		"undecided":      {chosen: speaking(0), operator: speaking(0), spoken: i18n.English},
		"operator":       {chosen: speaking(0), operator: speaking(i18n.French), written: i18n.French, spoken: i18n.French},
		"session choice": {chosen: speaking(i18n.English), operator: speaking(i18n.French), written: i18n.English, spoken: i18n.English},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			tongue := NewTongue(clitext.NewMessages(), want.chosen, want.operator)
			if tongue.Language() != want.written || tongue.Spoken() != want.spoken {
				t.Fatalf("written %v, spoken %v, want %v and %v", tongue.Language(), tongue.Spoken(), want.written, want.spoken)
			}
		})
	}
}

func TestTheAgentIsToldTheChoiceOfTheSessionNotOfTheOperator(t *testing.T) {
	cases := map[string]struct {
		chosen func() i18n.Language
		value  string
		told   bool
	}{
		"cannot choose": {},
		"undecided":     {chosen: speaking(0), told: true},
		"french":        {chosen: speaking(i18n.French), value: i18n.French.String(), told: true},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			event, told := NewTongue(clitext.NewMessages(), want.chosen, speaking(i18n.French)).Announcement()
			language, _ := event.Body.(contracts.LanguageEvent)
			if told != want.told || language.Language != want.value {
				t.Fatalf("announced %+v, %v, want value %q, %v", event, told, want.value, want.told)
			}
			if told && event.Body.Type() != contracts.EventLanguage {
				t.Fatalf("announced a %q event", event.Body.Type())
			}
		})
	}
}

func TestALineOfTheHostIsWrittenInTheLanguageOfTheSession(t *testing.T) {
	messages := clitext.NewMessages()
	for name, test := range map[string]struct {
		chosen, operator func() i18n.Language
		want             i18n.Language
	}{
		"chosen":            {speaking(i18n.French), nil, i18n.French},
		"from the operator": {nil, speaking(i18n.French), i18n.French},
		"nobody chose":      {nil, nil, i18n.English},
	} {
		t.Run(name, func(t *testing.T) {
			want := messages.For(test.want).Text(clitext.TurnParkStoreFailed, nil)
			if got := NewTongue(messages, test.chosen, test.operator).Text(clitext.TurnParkStoreFailed, nil); got != want {
				t.Fatalf("line is %q, want %q", got, want)
			}
		})
	}
}
