package launch_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

var errNoSuchProfile = errors.New("no such profile")

func refusing(name string) func(context.Context, launchtest.Account) error {
	return func(_ context.Context, asked launchtest.Account) error {
		if asked.Name == name {
			return errNoSuchProfile
		}
		return nil
	}
}

func requireText(t *testing.T, err error, english, french string) {
	t.Helper()
	messages := clitext.NewMessages()
	for lang, want := range map[i18n.Language]string{i18n.English: english, i18n.French: french} {
		if got, worded := messages.ErrorText(lang, err); !worded || got != want {
			t.Fatalf("in %s the refusal reads %q (worded %v), want %q", lang.String(), got, worded, want)
		}
	}
}

func TestTheAccountIsTheAskedOneThenTheAgentsThenTheMachines(t *testing.T) {
	cases := []struct {
		name, asked, agent, want string
	}{
		{"the asked account wins over the agent's", "pro", "perso", "pro"},
		{"the agent's account when none is asked", "", "perso", "perso"},
		{"the login of the machine when nothing is set", "", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := twoVendors()
			world.Profiles = map[string]launch.Profile{"rin": {Vendor: "banyan", Account: tc.agent}}
			got, err := chooserIn(world).PlanAccount(t.Context(), launch.Runtime{Agent: "rin"}, "", tc.asked)
			if err != nil || got != tc.want {
				t.Fatalf("PlanAccount = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestAnAccountIsCheckedOnTheVendorTheSessionRuns(t *testing.T) {
	world := twoVendors()
	runtime := launch.Runtime{Cmd: "cedar --effort medium"}
	if _, err := chooserIn(world).PlanAccount(t.Context(), runtime, "", "perso"); err != nil {
		t.Fatal(err)
	}
	if want := []launchtest.Account{{Vendor: "cedar", Name: "perso"}}; !slices.Equal(world.Accounts, want) {
		t.Fatalf("checked %+v, want %+v", world.Accounts, want)
	}
}

func TestAnUnknownAccountIsRefused(t *testing.T) {
	world := twoVendors()
	world.CheckAccount = refusing("ghost")
	chooser := chooserIn(world)
	if _, err := chooser.PlanAccount(t.Context(), launch.Runtime{Vendor: "banyan"}, "", "ghost"); !errors.Is(err, errNoSuchProfile) {
		t.Fatalf("PlanAccount of an unknown account = %v, want it refused", err)
	}
	if got, err := chooser.PlanAccount(t.Context(), launch.Runtime{Vendor: "banyan"}, "", "perso"); err != nil || got != "perso" {
		t.Fatalf("PlanAccount of a known account = %q, %v", got, err)
	}
}

func TestTheRefusedAccountOfAnAgentNamesTheAgent(t *testing.T) {
	world := twoVendors()
	world.Profiles = map[string]launch.Profile{"rin": {Vendor: "banyan", Account: "ghost"}}
	world.CheckAccount = refusing("ghost")
	_, err := chooserIn(world).PlanAccount(t.Context(), launch.Runtime{Agent: "rin"}, "", "")
	if !errors.Is(err, errNoSuchProfile) {
		t.Fatalf("PlanAccount = %v, want the refusal of the account kept", err)
	}
	requireText(t, err, `the account of agent "rin": no such profile`, `le compte de l'agent "rin" : no such profile`)
}

func TestAnAccountWithoutAKnownVendorIsRefused(t *testing.T) {
	unresolved := twoVendors()
	unresolved.Unresolved = errors.New("no backend")
	for name, world := range map[string]*launchtest.World{"nothing names a vendor": twoVendors(), "the vendor cannot be resolved": unresolved} {
		t.Run(name, func(t *testing.T) {
			_, err := chooserIn(world).PlanAccount(t.Context(), launch.Runtime{}, "", "ghost")
			if !errors.Is(err, launch.ErrAccountVendor) {
				t.Fatalf("PlanAccount = %v, want ErrAccountVendor", err)
			}
			if len(world.Accounts) != 0 {
				t.Fatalf("checked %+v although no vendor is known", world.Accounts)
			}
		})
	}
	_, err := chooserIn(unresolved).PlanAccount(t.Context(), launch.Runtime{}, "", "ghost")
	requireText(
		t, err,
		`account "ghost": no backend vendor is known for this session: pass --vendor, or set HERRSCHER_BACKEND: no backend`,
		`compte "ghost" : aucun fournisseur de backend n'est connu pour cette session : passez --vendor, ou réglez HERRSCHER_BACKEND : no backend`,
	)
}

func TestAnAccountOnAnotherHostIsCheckedThere(t *testing.T) {
	world := twoVendors()
	if _, err := chooserIn(world).PlanAccount(t.Context(), launch.Runtime{Vendor: "banyan"}, "box", "perso"); err != nil {
		t.Fatal(err)
	}
	if want := []launchtest.Account{{Host: "box", Vendor: "banyan", Name: "perso"}}; !slices.Equal(world.Accounts, want) {
		t.Fatalf("checked %+v, want %+v only", world.Accounts, want)
	}
}

func TestTheRefusalOfAnotherHostNamesIt(t *testing.T) {
	world := twoVendors()
	world.CheckAccount = refusing("perso")
	_, err := chooserIn(world).PlanAccount(t.Context(), launch.Runtime{Vendor: "banyan"}, "box", "perso")
	if !errors.Is(err, errNoSuchProfile) {
		t.Fatalf("PlanAccount = %v, want the refusal of the host kept", err)
	}
	requireText(t, err, `account "perso" cannot be used on host "box": no such profile`, `le compte "perso" ne peut pas servir sur l'hôte "box" : no such profile`)
}

func TestAHostThatDoesNotAnswerIsGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		world := twoVendors()
		world.CheckAccount = func(ctx context.Context, _ launchtest.Account) error {
			<-ctx.Done()
			return ctx.Err()
		}
		started := time.Now()
		_, err := chooserIn(world).PlanAccount(t.Context(), launch.Runtime{Vendor: "banyan"}, "box", "perso")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("PlanAccount = %v, want the check given up", err)
		}
		if waited := time.Since(started); waited != launch.AccountCheckTimeout {
			t.Fatalf("waited %v, want %v", waited, launch.AccountCheckTimeout)
		}
	})
}

func TestAConnectionIsCheckedOnTheVendorTheSessionRuns(t *testing.T) {
	notAKey := errors.New("not a key")
	var vendor, connection string
	world := twoVendors()
	world.CheckConnection = func(onVendor, asked string) error {
		vendor, connection = onVendor, asked
		return notAKey
	}
	if err := chooserIn(world).CheckConnection(t.Context(), launch.Runtime{Cmd: "banyan"}, "", "banyan:key-1"); !errors.Is(err, notAKey) {
		t.Fatalf("CheckConnection = %v, want the refusal returned", err)
	}
	if vendor != "banyan" || connection != "banyan:key-1" {
		t.Fatalf("checked %q on %q, want banyan:key-1 on banyan", connection, vendor)
	}
}

func TestAConnectionIsRefusedNextToAnAccountOrWithoutAVendor(t *testing.T) {
	world := twoVendors()
	world.CheckConnection = func(string, string) error {
		t.Error("the connection was checked although the session cannot take it")
		return nil
	}
	chooser := chooserIn(world)
	both := chooser.CheckConnection(t.Context(), launch.Runtime{Vendor: "banyan"}, "perso", "banyan:key-1")
	if !errors.Is(both, launch.ErrAccountConnection) {
		t.Fatalf("CheckConnection next to an account = %v, want ErrAccountConnection", both)
	}
	requireText(
		t, both,
		`account "perso" and connection "banyan:key-1": a session takes either an account (subscription) or a connection (API key), not both; drop one of them`,
		`compte "perso" et connexion "banyan:key-1" : une session prend soit un compte (abonnement), soit une connexion (clé d'API), pas les deux ; retirez l'un des deux`,
	)
	unknown := chooser.CheckConnection(t.Context(), launch.Runtime{}, "", "banyan:key-1")
	if !errors.Is(unknown, launch.ErrAccountVendor) {
		t.Fatalf("CheckConnection without a vendor = %v, want ErrAccountVendor", unknown)
	}
}

func TestASessionWithoutAConnectionSkipsItsCheck(t *testing.T) {
	world := twoVendors()
	world.CheckConnection = func(string, string) error { return errors.New("must not run") }
	if err := chooserIn(world).CheckConnection(t.Context(), launch.Runtime{Vendor: "banyan"}, "perso", ""); err != nil {
		t.Fatalf("CheckConnection without a connection = %v", err)
	}
}
