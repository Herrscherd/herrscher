package sessionstore_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func storeWithProfile(t *testing.T) (accounts.Store, string) {
	t.Helper()
	store := accounts.Store{Root: t.TempDir()}
	dir, err := store.Create(backendfixture.Kind, "perso")
	if err != nil {
		t.Fatal(err)
	}
	return store, dir
}

func profilesOf(store accounts.Store) sessionstore.Profiles {
	return sessionstore.Profiles{Open: func() (accounts.Store, error) { return store, nil }}
}

func TestAHostRefusesOnlyTheProfileItKnowsIsDisconnected(t *testing.T) {
	store, dir := storeWithProfile(t)
	for _, tc := range []struct {
		name   string
		answer string
		failed error
		want   error
	}{
		{"connected", "Logged in as the test account", nil, nil},
		{"disconnected", "Not logged in", nil, accounts.ErrDisconnected},
		{"no vendor CLI to ask", "", errors.New("not installed"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked map[string]string
			run := func(_ context.Context, _ string, env map[string]string) ([]byte, error) {
				asked = env
				return []byte(tc.answer), tc.failed
			}
			err := profilesOf(store).Usable(t.Context(), run, backendfixture.Kind, "perso")
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if !environmentNames(asked, dir) {
				t.Fatalf("the vendor CLI was asked with %v, want the profile %s", asked, dir)
			}
		})
	}
}

func environmentNames(env map[string]string, dir string) bool {
	for _, value := range env {
		if value == dir {
			return true
		}
	}
	return false
}

func TestAHostRefusesAProfileItDoesNotHave(t *testing.T) {
	store, _ := storeWithProfile(t)
	run := func(context.Context, string, map[string]string) ([]byte, error) {
		t.Fatal("a profile that is absent has no state to ask")
		return nil, nil
	}
	err := profilesOf(store).Usable(t.Context(), run, backendfixture.Kind, "ghost")
	if !errors.Is(err, accounts.ErrNotFound) || !errors.Is(err, sessionmove.ErrProfileUnavailable) {
		t.Fatalf("err = %v, want an unavailable profile that is not found", err)
	}
}

func TestAHostThatCannotReadItsAccountsDoesNotCallTheProfileUnavailable(t *testing.T) {
	unreadable := errors.New("no home directory")
	profiles := sessionstore.Profiles{Open: func() (accounts.Store, error) { return accounts.Store{}, unreadable }}
	err := profiles.Usable(t.Context(), nil, backendfixture.Kind, "perso")
	if !errors.Is(err, unreadable) || errors.Is(err, sessionmove.ErrProfileUnavailable) {
		t.Fatalf("err = %v, want a failure that does not name the profile", err)
	}
}
