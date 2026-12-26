package accountcmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestMain(m *testing.M) {
	backendfixture.Declare(&contracts.Default)
	os.Exit(m.Run())
}

func testNeeds(t *testing.T, users []string, resuming []string) (Needs, accounts.Store) {
	t.Helper()
	store := accounts.Store{Root: filepath.Join(t.TempDir(), "accounts")}
	return Needs{
		Messages: clitext.NewMessages(),
		Lang:     func() i18n.Language { return i18n.English },
		Store:    func() (accounts.Store, error) { return store, nil },
		Users: func(string, contracts.ProfileName, bool) ([]string, error) {
			return users, nil
		},
		Resuming: func(string) ([]string, error) { return resuming, nil },
	}, store
}

func createProfile(t *testing.T, store accounts.Store, name string) contracts.ProfileName {
	t.Helper()
	profile, err := contracts.ParseProfileName(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(backendfixture.Kind, profile); err != nil {
		t.Fatal(err)
	}
	return profile
}

func labelOf(t *testing.T, store accounts.Store, name string) string {
	t.Helper()
	profiles, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range profiles {
		if profile.Name == name {
			return profile.Label
		}
	}
	t.Fatalf("profile %q not listed", name)
	return ""
}

func TestLabelStoresTheTrimmedNameAndClearsItOnEmpty(t *testing.T) {
	needs, store := testNeeds(t, nil, nil)
	name := createProfile(t, store, "perso")
	text, err := needs.Label(context.Background(), backendfixture.Kind, name, "  Travail  ")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Travail") || labelOf(t, store, "perso") != "Travail" {
		t.Fatalf("label text %q, stored %q", text, labelOf(t, store, "perso"))
	}
	if _, err := needs.Label(context.Background(), backendfixture.Kind, name, "   "); err != nil {
		t.Fatal(err)
	}
	if labelOf(t, store, "perso") != "" {
		t.Fatalf("label not cleared: %q", labelOf(t, store, "perso"))
	}
}

func TestLabelRefusesALongNameOrAControlCharacter(t *testing.T) {
	needs, store := testNeeds(t, nil, nil)
	name := createProfile(t, store, "perso")
	for _, bad := range []string{strings.Repeat("a", 65), "deux\nlignes"} {
		_, err := needs.Label(context.Background(), backendfixture.Kind, name, bad)
		if !errors.Is(err, accounts.ErrLabel) {
			t.Fatalf("Label(%q) = %v, want ErrLabel", bad, err)
		}
	}
}

func TestLabelRestJoinsTheWordsOfTheName(t *testing.T) {
	needs, store := testNeeds(t, nil, nil)
	createProfile(t, store, "perso")
	if _, err := needs.LabelRest(context.Background(), []string{backendfixture.Kind}); err == nil {
		t.Fatal("LabelRest accepted a command without a profile")
	}
	if _, err := needs.LabelRest(context.Background(), []string{backendfixture.Kind, "perso", "Compte", "pro"}); err != nil {
		t.Fatal(err)
	}
	if labelOf(t, store, "perso") != "Compte pro" {
		t.Fatalf("stored label %q", labelOf(t, store, "perso"))
	}
}

func TestRefuseNamesTheSessionsUsingAProfile(t *testing.T) {
	free, _ := testNeeds(t, nil, nil)
	if err := free.Refuse(context.Background(), backendfixture.Kind, "perso"); err != nil {
		t.Fatalf("unused profile refused: %v", err)
	}
	busy, _ := testNeeds(t, []string{"alpha", "beta"}, nil)
	err := busy.Refuse(context.Background(), backendfixture.Kind, "perso")
	if !errors.Is(err, accounts.ErrInUse) {
		t.Fatalf("err = %v, want ErrInUse", err)
	}
	if !strings.Contains(err.Error(), "alpha, beta") {
		t.Fatalf("refusal does not name the sessions: %v", err)
	}
}

func TestRemoveDeletesAnUnusedProfileAndItsName(t *testing.T) {
	needs, store := testNeeds(t, nil, nil)
	name := createProfile(t, store, "perso")
	if _, err := needs.Label(context.Background(), backendfixture.Kind, name, "Travail"); err != nil {
		t.Fatal(err)
	}
	if _, err := needs.Remove(context.Background(), backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	profiles, err := store.List()
	if err != nil || len(profiles) != 0 {
		t.Fatalf("profiles after remove = %v, %v", profiles, err)
	}
	again := createProfile(t, store, "perso")
	if labelOf(t, store, string(again)) != "" {
		t.Fatal("a removed profile kept its name")
	}
}

func TestRemoveRefusesAProfileInUse(t *testing.T) {
	needs, store := testNeeds(t, []string{"alpha"}, nil)
	name := createProfile(t, store, "perso")
	if _, err := needs.Remove(context.Background(), backendfixture.Kind, name); !errors.Is(err, accounts.ErrInUse) {
		t.Fatalf("Remove while in use = %v, want ErrInUse", err)
	}
}

func TestDefaultWarnsOfTheSessionsThatResume(t *testing.T) {
	quiet, store := testNeeds(t, nil, nil)
	name := createProfile(t, store, "perso")
	text, err := quiet.Default(context.Background(), backendfixture.Kind, name)
	if err != nil || strings.Contains(text, "attention") {
		t.Fatalf("no resuming session: text %q err %v", text, err)
	}
	loud, _ := testNeeds(t, nil, []string{"alpha"})
	loud.Store = func() (accounts.Store, error) { return store, nil }
	text, err = loud.Default(context.Background(), backendfixture.Kind, name)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1 session", "alpha", "set-account"} {
		if !strings.Contains(text, want) {
			t.Fatalf("warning %q lacks %q", text, want)
		}
	}
}
