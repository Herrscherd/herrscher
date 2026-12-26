package host

import (
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheAccountsOfASessionOnAHostAreNotThoseOfThisMachine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []contracts.ProfileName{"perso", "work"} {
		if _, err := (accounts.Store{Root: accounts.DefaultRoot(home)}).Create(backendfixture.Kind, name); err != nil {
			t.Fatal(err)
		}
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for _, sess := range []state.Session{
		{Person: authz.LocalPersonID, Name: "here", Vendor: backendfixture.Kind, Account: "perso"},
		{Person: authz.LocalPersonID, Name: "away", Vendor: backendfixture.Kind, Host: "box", Account: "perso"},
	} {
		if err := st.AddSessionInSlot(sess, nil); err != nil {
			t.Fatal(err)
		}
	}

	here, err := listSessionAccounts(clitext.NewMessages(), i18n.English, st, "here")
	if err != nil {
		t.Fatal(err)
	}
	away, err := listSessionAccounts(clitext.NewMessages(), i18n.English, st, "away")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(here, "work") || !strings.Contains(here, "perso") {
		t.Errorf("accounts of a session here = %q, want the profiles of this machine", here)
	}
	if strings.Contains(away, "work") || !strings.Contains(away, "box") || !strings.Contains(away, "perso") {
		t.Errorf("accounts of a session on a host = %q, want the host and its account only", away)
	}
}
