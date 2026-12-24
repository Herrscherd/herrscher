package host

import (
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionSetTitlePersistsAndSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := titleStore(t, path, state.Session{Person: authz.LocalPersonID, Name: "alpha"})
	got, err := setSessionTitle(clitext.NewMessages(), st, i18n.English, "alpha", "Refacto auth")
	if err != nil {
		t.Fatalf("setSessionTitle: %v", err)
	}
	want := clitext.For(i18n.English).Text(clitext.HostSessionTitleSet, clitext.Params{clitext.ParamName: "alpha", clitext.ParamTitle: "Refacto auth"})
	if got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if sess, _ := reloaded.FindSession("alpha"); sess.Title != "Refacto auth" {
		t.Fatalf("persisted title = %q, want %q", sess.Title, "Refacto auth")
	}
}

func TestSessionSetTitleEmptyClearsTheTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := titleStore(t, path, state.Session{Person: authz.LocalPersonID, Name: "alpha", Title: "Refacto auth"})
	got, err := setSessionTitle(clitext.NewMessages(), st, i18n.French, "alpha", "")
	if err != nil {
		t.Fatalf("setSessionTitle: %v", err)
	}
	want := clitext.For(i18n.French).Text(clitext.HostSessionTitleReset, clitext.Params{clitext.ParamName: "alpha"})
	if got != want {
		t.Fatalf("reply = %q, want %q", got, want)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if sess, _ := reloaded.FindSession("alpha"); sess.Title != "" {
		t.Fatalf("persisted title = %q, want it cleared", sess.Title)
	}
}

func TestSessionSetTitleRefusesAnInvalidTitleAndKeepsTheOldOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := titleStore(t, path, state.Session{Person: authz.LocalPersonID, Name: "alpha", Title: "Refacto auth"})
	_, err := setSessionTitle(clitext.NewMessages(), st, i18n.English, "alpha", "two\nlines")
	if !errors.Is(err, state.ErrSessionTitle) {
		t.Fatalf("setSessionTitle(newline) = %v, want state.ErrSessionTitle", err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if sess, _ := reloaded.FindSession("alpha"); sess.Title != "Refacto auth" {
		t.Fatalf("persisted title = %q after a refused write, want the previous one", sess.Title)
	}
}

func TestSessionSetTitleRefusesAnUnknownSession(t *testing.T) {
	st := titleStore(t, filepath.Join(t.TempDir(), "state.json"))
	_, err := setSessionTitle(clitext.NewMessages(), st, i18n.English, "ghost", "Refacto auth")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) || notFound.Name != "ghost" {
		t.Fatalf("setSessionTitle(ghost) = %v, want NotFoundError for ghost", err)
	}
}

func TestSessionSetTitleVerbRunsThroughTheCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := titleStore(t, path, state.Session{Person: authz.LocalPersonID, Name: "alpha"})
	reg := sessionLeafRegistry(t, sessionTitleLeaf(testLeafNames(t), clitext.NewMessages(), st, fixedLanguage(i18n.English)))
	runSessionLeaf(t, reg, "set-title", contracts.Input{Args: map[string]string{paramName: "alpha", paramTitle: "Refacto auth"}})
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	if sess, _ := reloaded.FindSession("alpha"); sess.Title != "Refacto auth" {
		t.Fatalf("persisted title = %q after the command, want %q", sess.Title, "Refacto auth")
	}
}

func titleStore(t *testing.T, path string, sessions ...state.Session) *state.State {
	t.Helper()
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	for i := range sessions {
		if err = st.AddSessionInSlot(sessions[i], nil); err != nil {
			t.Fatalf("AddSessionInSlot(%q): %v", sessions[i].Name, err)
		}
	}
	return st
}
