package host

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionChangesRecordedBaseIsUsed(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", ChannelID: "chan-gamma", Dir: dir, Base: "feat"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := changesRegistry(t, st)

	out, err := runChanges(t, reg, "--name=gamma", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		BaseSource string `json:"baseSource"`
		Base       string `json:"base"`
		MergeBase  string `json:"mergeBase"`
		Head       string `json:"head"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.BaseSource != "recorded" || view.Base != "feat" {
		t.Fatalf("view = %+v, want recorded base feat", view)
	}
	if view.MergeBase != view.Head {
		t.Fatalf("merge base %q should be HEAD %q when the recorded base is HEAD's branch", view.MergeBase, view.Head)
	}
}

func TestSessionChangesOldSessionIsInferred(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	reg := changesRegistry(t, st)

	out, err := runChanges(t, reg, "--name=alpha", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		BaseSource string `json:"baseSource"`
		Base       string `json:"base"`
	}
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if view.BaseSource != "inferred" || view.Base != "main" {
		t.Fatalf("view = %+v, want inferred base main", view)
	}
}

func TestSessionChangesRefusesRecordedBaseLikeFlag(t *testing.T) {
	dir := changesFixtureRepo(t)
	st := sessionforgetest.State(t, dir, "")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "delta", ChannelID: "chan-delta", Dir: dir, Base: "--output=x"}, nil); err != nil {
		t.Fatal(err)
	}
	reg := changesRegistry(t, st)

	_, err := runChanges(t, reg, "--name=delta", "--json")
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("err = %v, want refusal for a base starting with a dash", err)
	}
}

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
