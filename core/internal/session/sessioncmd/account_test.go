package sessioncmd

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func accountNeeds(t *testing.T, st *state.State, messages *clitext.Messages) AccountNeeds {
	t.Helper()
	store := accounts.Store{Root: t.TempDir()}
	for _, name := range []contracts.ProfileName{"perso", "work"} {
		if _, err := store.Create(backendfixture.Kind, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetDefault(t.Context(), backendfixture.Kind, "work"); err != nil {
		t.Fatal(err)
	}
	profiles := sessionstore.Profiles{
		Open: func() (accounts.Store, error) { return store, nil },
		Home: func() (string, error) { return t.TempDir(), nil },
	}
	return AccountNeeds{
		Messages: messages,
		Language: speaking(i18n.English),
		Accounts: account.New(account.Needs{
			Sessions: sessionstore.Accounts{Store: st},
			Profiles: profiles,
			Claim:    func(string) (func(), bool) { return func() {}, true },
			Ends: func(session account.Session) (account.End, error) {
				return account.Local{Vendor: session.Vendor, Dir: session.Dir, Profiles: profiles}, nil
			},
			Restart: func(context.Context, string) error { return nil },
		}),
	}
}

func accountSessions(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, sess := range []state.Session{
		{Person: authz.LocalPersonID, Name: "here", Vendor: backendfixture.Kind, Account: "perso"},
		{Person: authz.LocalPersonID, Name: "away", Vendor: backendfixture.Kind, Host: "box", Account: "perso"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func TestTheAccountsOfASessionOnAHostAreNotThoseOfThisMachine(t *testing.T) {
	st := accountSessions(t)
	list := func(session string) string {
		reply, err := run(t, func(messages *clitext.Messages, name func(verb string) contracts.Name) contracts.LeafNode {
			return Accounts(name, accountNeeds(t, st, messages))
		}, i18n.English, "accounts", "--name", session)
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}

	here := list("here")
	away := list("away")

	if !strings.Contains(here, "work") || !strings.Contains(here, "perso") {
		t.Errorf("accounts of a session here = %q, want the profiles of this machine", here)
	}
	if strings.Contains(away, "work") || !strings.Contains(away, "box") || !strings.Contains(away, "perso") {
		t.Errorf("accounts of a session on a host = %q, want the host and its account only", away)
	}
}

func TestAccountChangeNoticeSaysWhenItTakesEffect(t *testing.T) {
	text := clitext.NewMessages().For(i18n.French)
	plain := changeText(text, account.Change{Session: "alpha", Account: "perso"})
	if !strings.Contains(plain, "effectif au prochain lancement") || !strings.Contains(plain, "garde l'ancien compte") {
		t.Fatalf("plain notice does not say the live bridge keeps the old account: %q", plain)
	}
	fresh := changeText(text, account.Change{Session: "alpha", Account: "perso", Fresh: true})
	if !strings.Contains(fresh, "n'est plus reprise") || !strings.Contains(fresh, "nouvelle s'ouvre") {
		t.Fatalf("fresh notice does not say the conversation is dropped: %q", fresh)
	}
	if defaulted := changeText(text, account.Change{Session: "alpha"}); !strings.Contains(defaulted, "le défaut du fournisseur") {
		t.Fatalf("default choice notice = %q, want it named as the vendor default", defaulted)
	}
	if native := changeText(text, account.Change{Session: "alpha", Account: contracts.NativeProfile}); !strings.Contains(native, "le compte natif") {
		t.Fatalf("native notice = %q, want it named as the native login", native)
	}
}
