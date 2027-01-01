package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func homeWithProfile(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir, err := accounts.Store{Root: accounts.DefaultRoot(home)}.Create(backendfixture.Kind, "perso")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestASessionMovedBackIsCheckedAgainstTheAccountsOfThisMachine(t *testing.T) {
	homeWithProfile(t)
	hosts := hostview.Moves{Placer: hostview.Placer{Profiles: agentlaunch.LocalProfiles(clitext.NewMessages())}}
	for _, tc := range []struct {
		account string
		want    error
	}{
		{"perso", nil},
		{"ghost", accounts.ErrNotFound},
	} {
		st := state.NewState(t.TempDir() + "/s.json")
		recorded := banyanOnBox()
		recorded.Host, recorded.Account = "build1", tc.account
		if err := st.AddSessionInSlot(recorded, nil); err != nil {
			t.Fatal(err)
		}
		session, err := sessionstore.Moving{Store: st}.Find(recorded.Name)
		if err != nil {
			t.Fatal(err)
		}
		if err = hosts.AllowAccount(t.Context(), session, ""); !errors.Is(err, tc.want) {
			t.Fatalf("account %q: err = %v, want %v", tc.account, err, tc.want)
		}
	}
}
