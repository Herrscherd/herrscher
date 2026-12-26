package home_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestARefusedHomeCarriesItsNotice(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		code   contracts.Code
		text   string
		french string
	}{
		{"unsupported type", &home.UnsupportedTypeError{Type: "thread"}, contracts.CodeUnsupportedHomeType, `home type "thread" unsupported`, "le type de salon d'accueil thread n'est pas pris en charge"},
		{"channel that is no home", &home.ChannelKindError{Channel: "123", Kind: "voice"}, contracts.CodeChannelKindUnder, `channel 123 is "voice": under must be category or forum (to run in an existing conversation, pass channel-id)`, "le salon 123 est de type voice : « under » doit être de type category ou forum (pour lancer une session dans une conversation existante, passez channel_id)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noticed, ok := errors.AsType[contracts.NoticeError](tc.err)
			if !ok || noticed.Notice().Code != tc.code {
				t.Fatalf("%v carries no notice %s", tc.err, tc.code.Key())
			}
			rendered, err := contracts.NewRenderer().Render(i18n.French, noticed.Notice())
			if err != nil {
				t.Fatal(err)
			}
			if tc.err.Error() != tc.text || rendered != tc.french {
				t.Fatalf("error %q and notice %q, want %q and %q", tc.err.Error(), rendered, tc.text, tc.french)
			}
		})
	}
}

func TestEverySentinelIsSaidInTheLanguageOfTheReader(t *testing.T) {
	messages := clitext.NewMessages()
	for _, sentinel := range []error{home.ErrConflictingChannel, home.ErrConflictingPlacement, home.ErrNoChannelAdmin, home.ErrSalonNotText} {
		english, inEnglish := messages.ErrorText(i18n.English, sentinel)
		french, inFrench := messages.ErrorText(i18n.French, sentinel)
		if !inEnglish || !inFrench || french == english {
			t.Errorf("%v reads %q in English and %q in French", sentinel, english, french)
		}
	}
}
