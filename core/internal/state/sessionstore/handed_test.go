package sessionstore

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func handedBy(t *testing.T, operator i18n.Language, sessions ...state.Session) Handed {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for idx := range sessions {
		sessions[idx].Person = authz.LocalPersonID
		if err := store.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	return Handed{Store: store, Language: func() i18n.Language { return operator }}
}

func TestTheHandedSessionSpeaksItsOwnLanguageOrTheOperators(t *testing.T) {
	for _, tc := range []struct {
		session  string
		operator i18n.Language
		want     i18n.Language
	}{
		{"own", i18n.English, i18n.French},
		{"bare", i18n.English, i18n.English},
		{"bare", i18n.French, i18n.French},
		{"bare", 0, 0},
	} {
		handed := handedBy(t, tc.operator, state.Session{Name: "own", ChannelID: "c1", Language: "fr"}, state.Session{Name: "bare", ChannelID: "c2"})
		session, found := handed.Find(tc.session)
		if !found || session.Language != tc.want {
			t.Fatalf("%s under %v = %+v, found = %v, want it in %v", tc.session, tc.operator, session, found, tc.want)
		}
		if session, found = handed.Find("ghost"); found {
			t.Fatalf("ghost = %+v, want no session", session)
		}
	}
}

func TestTheRootOfAHandedSessionIsTheTopOfItsTree(t *testing.T) {
	handed := handedBy(t, i18n.English, state.Session{Name: "top", ChannelID: "c1"}, state.Session{Name: "middle", ChannelID: "c2", Parent: "top"}, state.Session{Name: "leaf", ChannelID: "c3", Parent: "middle"})
	for _, name := range []string{"leaf", "middle", "top"} {
		if got := handed.Root(name); got != "top" {
			t.Errorf("Root(%s) = %q, want top", name, got)
		}
	}
}
