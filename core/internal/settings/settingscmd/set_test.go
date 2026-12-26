package settingscmd

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/language"
)

func requireReply(t *testing.T, built *rig, lang i18n.Language, key clitext.Key, params clitext.Params, argv ...string) {
	t.Helper()
	got, err := built.run(t.Context(), argv...)
	if err != nil {
		t.Fatalf("%v: %v", argv, err)
	}
	want, err := clitext.NewMessages().Text(lang, key, params)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("%v replied %q, want %q", argv, got, want)
	}
}

func TestSettingTheHomeNamesTheChannelTheWayItsGatewayShowsIt(t *testing.T) {
	built := newRig(t, "", nil)
	built.chosen.kind = "forum"
	requireReply(t, built, i18n.English, clitext.HostHomeSet, clitext.Params{clitext.ParamChannel: "#c1", clitext.ParamKind: "forum"}, familySet, "home", "--channel", "c1")
}

func TestSettingTheSourceNamesThePath(t *testing.T) {
	requireReply(t, newRig(t, "", nil), i18n.English, clitext.HostSourceSet, clitext.Params{clitext.ParamPath: "/src/herrscher"}, familySet, "source", "--path", "/src/herrscher")
}

func TestSettingTheLanguageRepliesInTheNewOne(t *testing.T) {
	built := newRig(t, "", nil)
	requireReply(t, built, i18n.French, clitext.HostLangSet, clitext.Params{clitext.ParamLang: "fr"}, familySet, "lang", "--lang", "fr")
	requireReply(t, built, i18n.English, clitext.HostLangReset, clitext.Params{clitext.ParamLang: "en"}, familySet, "lang", "--lang", language.Auto)
}

func TestARefusedChoiceKeepsItsCauseAndSaysWhatWentWrong(t *testing.T) {
	broken := errors.New("broken")
	_, unsupported := language.FromLocale("xx")
	cases := []struct {
		name  string
		given choices
		argv  []string
		cause error
		told  error
		key   clitext.Key
		data  clitext.Params
	}{
		{name: "unknown language", argv: []string{"lang", "--lang", "xx"}, cause: language.ErrUnsupportedLang, told: unsupported, key: clitext.HostErrUnsupportedLang, data: clitext.Params{clitext.ParamLang: "xx", clitext.ParamChoices: clitext.Choices(language.Settings())}},
		{name: "unreadable channel", given: choices{unseen: broken}, argv: []string{"home", "--channel", "c1"}, cause: broken, told: broken, key: clitext.HostErrInspectChannel},
		{name: "unsaved home", given: choices{kind: "category", unkept: broken}, argv: []string{"home", "--channel", "c1"}, cause: broken, told: broken, key: clitext.HostErrPersist},
		{name: "unsaved source", given: choices{unkept: broken}, argv: []string{"source", "--path", "/src"}, cause: broken, told: broken, key: clitext.HostErrPersist},
		{name: "unsaved language", given: choices{unkept: broken}, argv: []string{"lang", "--lang", "fr"}, cause: broken, told: broken, key: clitext.HostErrPersist},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			built := newRig(t, "", nil)
			*built.chosen = tc.given
			_, err := built.run(t.Context(), append([]string{familySet}, tc.argv...)...)
			if !errors.Is(err, tc.cause) {
				t.Fatalf("err = %v, want the cause %v", err, tc.cause)
			}
			messages := clitext.NewMessages()
			for _, lang := range []i18n.Language{i18n.English, i18n.French} {
				want := messages.CausedText(lang, tc.told, tc.key, tc.data)
				if got, _ := messages.ErrorText(lang, err); got != want {
					t.Errorf("%v: %q, want %q", lang, got, want)
				}
			}
		})
	}
}

func TestAPlainChannelIsRefusedAsHomeWithItsOwnNotice(t *testing.T) {
	built := newRig(t, "", nil)
	built.chosen.kind = "text"
	_, err := built.run(t.Context(), familySet, "home", "--channel", "c1")
	if _, ok := errors.AsType[*settings.HomeKindError](err); !ok {
		t.Fatalf("err = %v, want the HomeKindError of the domain", err)
	}
}
