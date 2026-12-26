package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionInfosExposeRecordedBase(t *testing.T) {
	st := sessionforgetest.State(t, t.TempDir(), "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", ChannelID: "chan-gamma", Base: "develop"}, nil); err != nil {
		t.Fatal(err)
	}

	bases := make(map[string]string)
	for _, info := range sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 0), knownTermsOfSessions(nil)) {
		bases[info.Name] = info.Base
	}
	if bases["gamma"] != "develop" || bases["alpha"] != "" {
		t.Fatalf("bases = %v, want gamma develop and alpha empty", bases)
	}
}

func TestSessionInfosCarryTheTitle(t *testing.T) {
	st := sessionforgetest.State(t, t.TempDir(), "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", ChannelID: "chan-gamma", Title: "Inventaire du protocole"}, nil); err != nil {
		t.Fatal(err)
	}

	titles := make(map[string]string)
	for _, info := range sessionInfos(t.Context(), st, t.TempDir(), transcripts.NewCache(discardLogger()), nil, compactPolicy(t, 0), knownTermsOfSessions(nil)) {
		titles[info.Name] = info.Title
	}
	if titles["gamma"] != "Inventaire du protocole" || titles["alpha"] != "" {
		t.Fatalf("titles = %v, want gamma titled and alpha untitled", titles)
	}
}
