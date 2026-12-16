package host

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionSetTitlePersistsAndSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := titleStore(t, path, state.Session{Person: state.LocalPersonID, Name: "alpha"})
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
	st := titleStore(t, path, state.Session{Person: state.LocalPersonID, Name: "alpha", Title: "Refacto auth"})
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
	st := titleStore(t, filepath.Join(t.TempDir(), "state.json"), state.Session{Person: state.LocalPersonID, Name: "alpha", Title: "Refacto auth"})
	_, err := setSessionTitle(clitext.NewMessages(), st, i18n.English, "alpha", "two\nlines")
	if !errors.Is(err, state.ErrSessionTitle) {
		t.Fatalf("setSessionTitle(newline) = %v, want state.ErrSessionTitle", err)
	}
	if sess, _ := st.FindSession("alpha"); sess.Title != "Refacto auth" {
		t.Fatalf("title = %q after a refused write, want the previous one", sess.Title)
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

func TestSessionSetTitleTableValidation(t *testing.T) {
	cases := []struct {
		name    string
		title   string
		wantErr bool
	}{
		{name: "plain", title: "Refacto auth"},
		{name: "limit", title: strings.Repeat("a", state.MaxSessionTitleRunes)},
		{name: "over the limit", title: strings.Repeat("a", state.MaxSessionTitleRunes+1), wantErr: true},
		{name: "control character", title: "a\x07b", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := titleStore(t, filepath.Join(t.TempDir(), "state.json"), state.Session{Person: state.LocalPersonID, Name: "alpha"})
			_, err := setSessionTitle(clitext.NewMessages(), st, i18n.English, "alpha", tc.title)
			if tc.wantErr != errors.Is(err, state.ErrSessionTitle) {
				t.Fatalf("setSessionTitle(%q) error = %v, want invalid=%v", tc.title, err, tc.wantErr)
			}
		})
	}
}

func TestSessionSetTitleVerbRunsThroughTheCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := titleStore(t, path, state.Session{Person: state.LocalPersonID, Name: "alpha"})
	cmd := mustCmd(sessionTitleVerb(clitext.NewMessages(), st, fixedLanguage(i18n.English)))
	in := contracts.Input{Args: map[string]string{paramName: "alpha", paramTitle: "Refacto auth"}}
	if _, err := cmd.Run(context.Background(), in); err != nil {
		t.Fatalf("session set-title alpha: %v", err)
	}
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
		if err := st.AddSessionInSlot(sessions[i], nil); err != nil {
			t.Fatalf("AddSessionInSlot(%q): %v", sessions[i].Name, err)
		}
	}
	return st
}
