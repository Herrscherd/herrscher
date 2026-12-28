package host

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/language"
)

func runLang(t *testing.T, st *state.State, lang string) error {
	t.Helper()
	leaf := sessionLeafFor("lang", sessioncmd.Lang(testSessionLeafNames(), sessioncmd.PreferenceNeeds{
		Messages:    clitext.NewMessages(),
		Language:    fixedLanguage(i18n.English),
		Preferences: sessionstore.Preferences{Store: st},
	}))
	_, err := leaf.Run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{paramName: "alpha", "lang": lang}})
	return err
}

func TestSessionLangVerbRunsThroughTheCommand(t *testing.T) {
	st := languageStore(t, state.Session{Person: authz.LocalPersonID, Name: "alpha"})
	if err := runLang(t, st, "fr"); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("alpha"); sess.Language != "fr" {
		t.Fatalf("stored language = %q after the command, want fr", sess.Language)
	}
}

func TestSessionLangRefusesAnythingOutsideTheClosedSetInTheSessionLanguage(t *testing.T) {
	st := languageStore(t, state.Session{Person: authz.LocalPersonID, Name: "alpha", Language: "fr"})
	err := runLang(t, st, "klingon")
	if !errors.Is(err, language.ErrUnsupportedLang) {
		t.Fatalf("lang klingon = %v, want language.ErrUnsupportedLang", err)
	}
	phrase, textErr := clitext.Text(i18n.French, clitext.HostErrUnsupportedLang, clitext.Params{clitext.ParamLang: "klingon", clitext.ParamChoices: clitext.Choices(language.Settings())})
	if textErr != nil {
		t.Fatal(textErr)
	}
	got := errortext.Localize(clitext.NewMessages(), commandErrorLanguage(st, i18n.English, contracts.Input{Args: map[string]string{paramName: "alpha"}}, paramName), err).Error()
	if !strings.Contains(got, phrase) || strings.Contains(got, language.ErrUnsupportedLang.Error()) {
		t.Fatalf("error for a french session = %q, want the french phrase %q", got, phrase)
	}
}

func TestLocalizeHostErrorTranslatesEverySentinelInOneError(t *testing.T) {
	err := fmt.Errorf("%w; %w", live.ErrNoPendingChoice, live.ErrNoPendingChoice)
	got := errortext.Localize(clitext.NewMessages(), i18n.French, err).Error()
	if strings.Contains(got, live.ErrNoPendingChoice.Error()) {
		t.Fatalf("%q still carries the english sentinel %q", got, live.ErrNoPendingChoice.Error())
	}
	phrase, textErr := clitext.Text(i18n.French, clitext.Key("cli.host.fault.no_pending_choice"), nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if !strings.Contains(got, phrase) {
		t.Fatalf("%q does not carry the french phrase of no_pending_choice (%q)", got, phrase)
	}
}

func TestCommandErrorsUseTheTargetSessionLanguage(t *testing.T) {
	st := languageStore(t, state.Session{Person: authz.LocalPersonID, Name: "fr-s", Language: "fr"}, state.Session{Person: authz.LocalPersonID, Name: "bare"})
	cases := []struct {
		name     string
		args     map[string]string
		operator i18n.Language
		want     i18n.Language
	}{
		{"targeted french session wins over an english operator", map[string]string{paramName: "fr-s"}, i18n.English, i18n.French},
		{"session without language follows the operator", map[string]string{paramName: "bare"}, i18n.French, i18n.French},
		{"no session named follows the operator", make(map[string]string), i18n.French, i18n.French},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := contracts.Input{Args: tc.args}
			if got := commandErrorLanguage(st, tc.operator, in, paramName); got != tc.want {
				t.Fatalf("commandErrorLanguage = %v, want %v", got, tc.want)
			}
		})
	}
}
