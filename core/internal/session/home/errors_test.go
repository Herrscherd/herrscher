package home_test

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestARefusedHomeSaysTheSameThroughItsNoticeAndItsError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code contracts.Code
		text string
	}{
		{"unsupported type", &home.UnsupportedTypeError{Type: "thread"}, contracts.CodeUnsupportedHomeType, `home type "thread" unsupported`},
		{"channel that is no home", &home.ChannelKindError{Channel: "123", Kind: "voice"}, contracts.CodeChannelKindUnder, `channel 123 is "voice": under must be category or forum (to run in an existing conversation, pass channel-id)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			noticed, ok := errors.AsType[contracts.NoticeError](tc.err)
			if !ok || noticed.Notice().Code != tc.code {
				t.Fatalf("%v carries no notice %s", tc.err, tc.code.Key())
			}
			rendered, err := contracts.NewRenderer().Render(i18n.English, noticed.Notice())
			if err != nil {
				t.Fatal(err)
			}
			if tc.err.Error() != tc.text || rendered != tc.text {
				t.Fatalf("error %q and notice %q, want %q", tc.err.Error(), rendered, tc.text)
			}
		})
	}
}

func TestEverySentinelReadsAsItsCatalogueSentence(t *testing.T) {
	messages := clitext.NewMessages()
	for _, sentinel := range []error{home.ErrConflictingChannel, home.ErrConflictingPlacement, home.ErrNoChannelAdmin, home.ErrSalonNotText} {
		english, translated := messages.ErrorText(i18n.English, sentinel)
		if !translated || english != sentinel.Error() {
			t.Errorf("catalogue says %q, the sentinel says %q", english, sentinel.Error())
		}
		if french, _ := messages.ErrorText(i18n.French, sentinel); french == english {
			t.Errorf("%q has no French sentence", english)
		}
	}
}
