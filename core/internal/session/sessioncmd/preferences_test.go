package sessioncmd

import (
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/language"
)

type keptPreferences struct {
	language string
	title    string
	percent  *int
	writes   int
	refusal  error
}

func (k *keptPreferences) keep(name string, change func()) error {
	if k.refusal != nil {
		return k.refusal
	}
	if name != "alpha" {
		return &roster.NotFoundError{Name: name}
	}
	k.writes++
	change()
	return nil
}

func (k *keptPreferences) Speak(name, lang string) error {
	return k.keep(name, func() { k.language = lang })
}

func (k *keptPreferences) Title(name, raw string) (string, error) {
	err := k.keep(name, func() { k.title = strings.TrimSpace(raw) })
	return k.title, err
}

func (k *keptPreferences) CompactAt(name string, percent *int) error {
	return k.keep(name, func() { k.percent = percent })
}

func prefer(t *testing.T, kept *keptPreferences, operator i18n.Language, args ...string) (string, error) {
	t.Helper()
	return dispatch(t.Context(), t, func(messages *clitext.Messages, name naming) []contracts.Command {
		needs := PreferenceNeeds{Messages: messages, Language: speaking(operator), Preferences: kept}
		return []contracts.Command{Lang(name, needs), Title(name, needs), SetCompact(name, needs)}
	}, operator, args...)
}

func TestLangAnswersInTheLanguageItKeeps(t *testing.T) {
	kept := &keptPreferences{}
	got, err := prefer(t, kept, i18n.English, "lang", "--name", "alpha", "--lang", "fr")
	if err != nil {
		t.Fatal(err)
	}
	want := clitext.For(i18n.French).Text(clitext.HostSessionLangSet, clitext.Params{clitext.ParamName: "alpha", clitext.ParamLang: "fr"})
	if got != want {
		t.Fatalf("reply = %q, want the french %q", got, want)
	}
	if kept.language != "fr" {
		t.Fatalf("language kept = %q, want fr", kept.language)
	}
}

func TestLangAutoFollowsTheOperatorAgain(t *testing.T) {
	kept := &keptPreferences{language: "fr"}
	got, err := prefer(t, kept, i18n.French, "lang", "--name", "alpha", "--lang", language.Auto)
	if err != nil {
		t.Fatal(err)
	}
	want := clitext.For(i18n.French).Text(clitext.HostSessionLangReset, clitext.Params{clitext.ParamName: "alpha", clitext.ParamLang: "fr"})
	if got != want {
		t.Fatalf("reply = %q, want the french %q", got, want)
	}
	if kept.language != "" {
		t.Fatalf("language kept = %q, want none", kept.language)
	}
}

func TestLangRefusesALanguageThatIsNotTranslated(t *testing.T) {
	kept := &keptPreferences{language: "fr"}
	_, err := prefer(t, kept, i18n.English, "lang", "--name", "alpha", "--lang", "klingon")
	if !errors.Is(err, language.ErrUnsupportedLang) {
		t.Fatalf("err = %v, want language.ErrUnsupportedLang", err)
	}
	if kept.writes != 0 || kept.language != "fr" {
		t.Fatalf("a refused language was kept: %+v", kept)
	}
}

func TestATitleIsConfirmedAsItIsKept(t *testing.T) {
	kept := &keptPreferences{}
	got, err := prefer(t, kept, i18n.English, "set-title", "--name", "alpha", "--title", "  Refacto auth ")
	if err != nil {
		t.Fatal(err)
	}
	want := clitext.For(i18n.English).Text(clitext.HostSessionTitleSet, clitext.Params{clitext.ParamName: "alpha", clitext.ParamTitle: "Refacto auth"})
	if got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}

func TestAnEmptyTitleIsConfirmedAsForgotten(t *testing.T) {
	kept := &keptPreferences{title: "Refacto auth"}
	got, err := prefer(t, kept, i18n.French, "set-title", "--name", "alpha", "--title", "")
	if err != nil {
		t.Fatal(err)
	}
	want := clitext.For(i18n.French).Text(clitext.HostSessionTitleReset, clitext.Params{clitext.ParamName: "alpha"})
	if got != want || kept.title != "" {
		t.Fatalf("reply = %q with title %q, want %q and no title", got, kept.title, want)
	}
}

func TestSetCompactKeepsAPercentOrForgetsIt(t *testing.T) {
	kept := &keptPreferences{}
	if _, err := prefer(t, kept, i18n.English, "set-compact", "--name", "alpha", "--percent", "70"); err != nil {
		t.Fatal(err)
	}
	if kept.percent == nil || *kept.percent != 70 {
		t.Fatalf("percent kept = %v, want 70", kept.percent)
	}
	if _, err := prefer(t, kept, i18n.English, "set-compact", "--name", "alpha"); err != nil {
		t.Fatal(err)
	}
	if kept.percent != nil {
		t.Fatalf("percent kept = %d, want none", *kept.percent)
	}
	for _, refused := range []string{"beaucoup", "1000"} {
		if _, err := prefer(t, kept, i18n.English, "set-compact", "--name", "alpha", "--percent", refused); err == nil {
			t.Fatalf("a percent of %q was accepted", refused)
		}
	}
	if kept.writes != 2 {
		t.Fatalf("%d writes, want none for a refused percent", kept.writes)
	}
}

func TestAPreferenceNamesTheSessionItDoesNotFind(t *testing.T) {
	refusal := errors.New("disk full")
	for _, args := range [][]string{
		{"lang", "--lang", "fr"},
		{"lang", "--lang", language.Auto},
		{"set-title", "--title", "Refacto auth"},
		{"set-compact", "--percent", "70"},
	} {
		_, err := prefer(t, &keptPreferences{}, i18n.English, append(slices.Clone(args), "--name", "ghost")...)
		if missing, ok := errors.AsType[*roster.NotFoundError](err); !ok || missing.Name != "ghost" {
			t.Fatalf("%v of an unknown session = %v, want it reported as missing", args, err)
		}
		if _, err := prefer(t, &keptPreferences{refusal: refusal}, i18n.English, append(slices.Clone(args), "--name", "alpha")...); !errors.Is(err, refusal) {
			t.Fatalf("%v that is not kept = %v, want its cause", args, err)
		}
	}
}
