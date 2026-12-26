package host

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func homeWithProfile(t *testing.T, name contracts.ProfileName) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir, err := accounts.Store{Root: accounts.DefaultRoot(home)}.Create(backendfixture.Kind, name)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAHostRefusesOnlyTheProfileItKnowsIsDisconnected(t *testing.T) {
	dir := homeWithProfile(t, "perso")
	for _, tc := range []struct {
		name   string
		answer string
		failed error
		want   error
	}{
		{"connected", "Logged in as the test account", nil, nil},
		{"disconnected", "Not logged in", nil, errAccountDisconnected},
		{"no vendor CLI to ask", "", errors.New("not installed"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked map[string]string
			run := func(_ context.Context, _ string, env map[string]string) ([]byte, error) {
				asked = env
				return []byte(tc.answer), tc.failed
			}
			err := requireConnectedProfile(t.Context(), run, clitext.NewMessages(), backendfixture.Kind, "perso")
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
	homeWithProfile(t, "perso")
	run := func(context.Context, string, map[string]string) ([]byte, error) {
		t.Fatal("a profile that is absent has no state to ask")
		return nil, nil
	}
	err := requireConnectedProfile(t.Context(), run, clitext.NewMessages(), backendfixture.Kind, "ghost")
	if !errors.Is(err, accounts.ErrNotFound) || !errors.Is(err, sessionmove.ErrProfileUnavailable) {
		t.Fatalf("err = %v, want an unavailable profile that is not found", err)
	}
}

func TestAHostThatCannotReadItsAccountsDoesNotCallTheProfileUnavailable(t *testing.T) {
	t.Setenv("HOME", "")
	err := requireConnectedProfile(t.Context(), nil, clitext.NewMessages(), backendfixture.Kind, "perso")
	if err == nil || errors.Is(err, sessionmove.ErrProfileUnavailable) {
		t.Fatalf("err = %v, want a failure that does not name the profile", err)
	}
}

func hostAnswering(t *testing.T, script string) remoteAccounts {
	t.Helper()
	bin := t.TempDir() + "/herrscher"
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return newRemoteAccounts("build1", sessionmove.RemoteWorktree{
		Run: runner.Local{}, Bin: bin, Instance: "instance", Dir: "/", Backend: backendfixture.Kind,
	})
}

func TestTheRefusalOfAHostAccountNamesTheCommandThatConnectsIt(t *testing.T) {
	end := hostAnswering(t, "echo 'herrscher-move-fault: profile-unavailable' >&2; exit 1")
	err := end.check(t.Context(), "perso")
	if !errors.Is(err, errRemoteProfileAbsent) {
		t.Fatalf("err = %v, want errRemoteProfileAbsent", err)
	}
	command := "herrscher account add " + backendfixture.Kind + " perso --host build1"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text, _ := clitext.NewMessages().ErrorText(lang, err); !strings.Contains(text, command) {
			t.Fatalf("refusal in %s = %q, want the command %q", lang, text, command)
		}
	}
}

func TestTheSuggestedCommandOfAHostAccountIsSafeToPaste(t *testing.T) {
	refusal := &hostAccountError{Vendor: backendfixture.Kind, Name: "x; id", Host: "$(id)"}
	want := "herrscher account add " + backendfixture.Kind + " 'x; id' --host '$(id)'"
	if text := refusal.Error(); !strings.Contains(text, want) {
		t.Fatalf("refusal = %q, want the command %q", text, want)
	}
}

func TestAnImpossibleAccountNameIsRefusedWithoutAskingTheHost(t *testing.T) {
	asked := t.TempDir() + "/asked"
	end := hostAnswering(t, "touch "+asked)
	for _, name := range []string{"x; id", "../x", "a/b", "$(id)"} {
		if err := end.check(t.Context(), name); !errors.Is(err, errAccountBadValue) {
			t.Fatalf("check(%q) = %v, want errAccountBadValue", name, err)
		}
	}
	if _, err := os.Stat(asked); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the host was asked, stat err = %v", err)
	}
}

func TestASessionMovedBackIsCheckedAgainstTheAccountsOfThisMachine(t *testing.T) {
	homeWithProfile(t, "perso")
	hosts := moveHosts{hostPlacer: hostPlacer{messages: clitext.NewMessages()}}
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
		session, err := movingSessions{store: st}.Find(recorded.Name)
		if err != nil {
			t.Fatal(err)
		}
		if err = hosts.AllowAccount(t.Context(), session, ""); !errors.Is(err, tc.want) {
			t.Fatalf("account %q: err = %v, want %v", tc.account, err, tc.want)
		}
	}
}
