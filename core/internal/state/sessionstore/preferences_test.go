package sessionstore_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func preferencesAt(t *testing.T, path string) sessionstore.Preferences {
	t.Helper()
	store := state.NewState(path)
	if err := store.AddSessionInSlot(state.Session{Name: "alpha", Person: authz.LocalPersonID}, nil); err != nil {
		t.Fatal(err)
	}
	return sessionstore.Preferences{Store: store}
}

func savedAlpha(t *testing.T, path string) state.Session {
	t.Helper()
	store, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	session, found := store.FindSession("alpha")
	if !found {
		t.Fatal("alpha was not saved")
	}
	return session
}

func TestPreferencesSurviveAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	kept := preferencesAt(t, path)
	title, err := kept.Title("alpha", "Refacto auth")
	if err != nil || title != "Refacto auth" {
		t.Fatalf("title = %q, %v, want it as it was written", title, err)
	}
	if err := errors.Join(kept.Speak("alpha", "fr"), kept.CompactAt("alpha", new(70))); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, path); saved.Title != "Refacto auth" || saved.Language != "fr" || saved.CompactPercent == nil || *saved.CompactPercent != 70 {
		t.Fatalf("saved title %q, language %q, percent %v", saved.Title, saved.Language, saved.CompactPercent)
	}

	if title, err := kept.Title("alpha", ""); err != nil || title != "" {
		t.Fatalf("title = %q, %v, want it forgotten", title, err)
	}
	if err := errors.Join(kept.Speak("alpha", ""), kept.CompactAt("alpha", nil)); err != nil {
		t.Fatal(err)
	}
	if saved := savedAlpha(t, path); saved.Title != "" || saved.Language != "" || saved.CompactPercent != nil {
		t.Fatalf("saved title %q, language %q, percent %v, want none", saved.Title, saved.Language, saved.CompactPercent)
	}
}

func TestARefusedTitleKeepsTheOldOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	kept := preferencesAt(t, path)
	if _, err := kept.Title("alpha", "Refacto auth"); err != nil {
		t.Fatal(err)
	}
	if _, err := kept.Title("alpha", "two\nlines"); !errors.Is(err, state.ErrSessionTitle) {
		t.Fatalf("err = %v, want state.ErrSessionTitle", err)
	}
	if saved := savedAlpha(t, path); saved.Title != "Refacto auth" {
		t.Fatalf("saved title = %q, want the previous one", saved.Title)
	}
}

func TestPreferencesOfAnUnknownSessionAreRefused(t *testing.T) {
	kept := preferencesAt(t, filepath.Join(t.TempDir(), "state.json"))
	_, titled := kept.Title("ghost", "Refacto auth")
	for change, err := range map[string]error{
		"title":   titled,
		"speak":   kept.Speak("ghost", "fr"),
		"compact": kept.CompactAt("ghost", new(70)),
	} {
		if missing, ok := errors.AsType[*roster.NotFoundError](err); !ok || missing.Name != "ghost" {
			t.Fatalf("%s of an unknown session = %v, want it reported as missing", change, err)
		}
	}
}
