package state_test

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionModelAndEffortComeFromTheCatalogThenTheInvocation(t *testing.T) {
	for _, c := range []struct {
		name          string
		sess          state.Session
		model, effort string
	}{
		{
			name:   "le catalogue prime sur l'invocation",
			sess:   state.Session{ModelID: "banyan-opal-5", Cmd: "banyan --model banyan-opal-4-8 --effort low"},
			model:  "banyan-opal-5",
			effort: "low",
		},
		{
			name:   "sans catalogue, l'invocation dit le modele",
			sess:   state.Session{Cmd: "banyan --model banyan-opal-4-8 --effort medium"},
			model:  "banyan-opal-4-8",
			effort: "medium",
		},
		{
			name:   "la forme collee est lue aussi",
			sess:   state.Session{Cmd: "cedar --model=gum-5.6 --effort=high"},
			model:  "gum-5.6",
			effort: "high",
		},
		{
			name: "un backend sans ces drapeaux ne rend rien",
			sess: state.Session{Cmd: "agent"},
		},
		{
			name: "un drapeau sans valeur ne rend rien",
			sess: state.Session{Cmd: "banyan --model"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.sess.LaunchedModel(); got != c.model {
				t.Errorf("modele = %q, attendu %q", got, c.model)
			}
			if got := c.sess.LaunchedEffort(); got != c.effort {
				t.Errorf("effort = %q, attendu %q", got, c.effort)
			}
		})
	}
}

func TestASessionSpeaksTheLanguageRecordedForIt(t *testing.T) {
	for recorded, want := range map[string]i18n.Language{"fr": i18n.French, "en": i18n.English, "": 0, "klingon": 0} {
		if got := (state.Session{Language: recorded}).SpokenLanguage(); got != want {
			t.Errorf("language recorded %q is read as %v, want %v", recorded, got, want)
		}
	}
}

func TestTheLanguageOfASessionFallsBackToTheOperator(t *testing.T) {
	if got := (state.Session{Language: "fr"}).LanguageOr(i18n.English); got != i18n.French {
		t.Fatalf("LanguageOr on a French session = %v, want French", got)
	}
	if got := (state.Session{}).LanguageOr(i18n.French); got != i18n.French {
		t.Fatalf("LanguageOr on a session that chose nothing = %v, want the one of the operator", got)
	}
}
