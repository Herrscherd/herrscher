package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func languageStore(t *testing.T, sessions ...state.Session) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for i := range sessions {
		if err := st.AddSessionInSlot(sessions[i], nil); err != nil {
			t.Fatalf("AddSessionInSlot(%q): %v", sessions[i].Name, err)
		}
	}
	return st
}

func TestBuilderRepliesFollowTheTargetSessionLanguage(t *testing.T) {
	st := languageStore(t, state.Session{Person: authz.LocalPersonID, Name: "fr-s", Language: "fr"})
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	reg := approveOver(t, st, testApprovals(t), sessions, accessOver(t, st, sessions))
	got, err := dispatchText(t.Context(), reg, []string{"approve", "mode", "fr-s", "bypass"})
	if err != nil {
		t.Fatalf("approve mode: %v", err)
	}
	want := clitext.For(i18n.French).Text(clitext.SessionModeSet, clitext.Params{clitext.ParamName: "fr-s", clitext.ParamMode: "bypass"})
	if got != want {
		t.Fatalf("reply to an english operator about a french session = %q, want %q", got, want)
	}
}

func TestNamedSessionLanguageFallsBackToTheOperator(t *testing.T) {
	st := languageStore(
		t,
		state.Session{Person: authz.LocalPersonID, Name: "fr-s", Language: "fr"},
		state.Session{Person: authz.LocalPersonID, Name: "en-s", Language: "en"},
		state.Session{Person: authz.LocalPersonID, Name: "bare-s"},
	)
	cases := []struct {
		name     string
		session  string
		operator i18n.Language
		want     i18n.Language
	}{
		{"french session with english operator", "fr-s", i18n.English, i18n.French},
		{"english session with french operator", "en-s", i18n.French, i18n.English},
		{"unknown session follows the operator", "ghost", i18n.French, i18n.French},
		{"session without language follows the operator", "bare-s", i18n.French, i18n.French},
		{"zero operator resolves to english", "ghost", 0, i18n.English},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := namedSessionLanguage(st, tc.session, tc.operator); got != tc.want {
				t.Fatalf("namedSessionLanguage(%q, %v) = %v, want %v", tc.session, tc.operator, got, tc.want)
			}
		})
	}
}

func TestHandoffBriefDirectiveFollowsTheSessionLanguage(t *testing.T) {
	st := languageStore(
		t,
		state.Session{Person: authz.LocalPersonID, Name: "fr-s", Language: "fr"},
		state.Session{Person: authz.LocalPersonID, Name: "en-s", Language: "en"},
		state.Session{Person: authz.LocalPersonID, Name: "bare-s"},
	)
	cases := []struct {
		name     string
		session  string
		operator i18n.Language
		want     string
	}{
		{"french session with english operator", "fr-s", i18n.English, " Write the brief in French."},
		{"english session with french operator", "en-s", i18n.French, " Write the brief in English."},
		{"session without language follows the french operator", "bare-s", i18n.French, " Write the brief in French."},
		{"unknown session follows the english operator", "ghost", i18n.English, " Write the brief in English."},
		{"session without language and operator without language has no directive", "bare-s", 0, ""},
		{"unknown session and operator without language has no directive", "ghost", 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := handoffBriefTaskFor(st, tc.session, tc.operator)
			if got != handoffBriefTask+tc.want {
				t.Fatalf("brief task = %q, want %q", got, handoffBriefTask+tc.want)
			}
		})
	}
	if got := briefLanguageDirective(0); got != "" {
		t.Fatalf("zero language directive = %q, want none", got)
	}
}
