package launchview

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/usage"
)

type fixedFallback struct {
	choice usage.Choice
	vendor string
}

func (f fixedFallback) Balance(context.Context, string, string) usage.Choice { return f.choice }

func (f fixedFallback) TokenConnection(_ context.Context, person, vendor string) bool {
	return person != "" && vendor == f.vendor
}

func TestTheBalanceOfTheAccountsReachesTheLaunch(t *testing.T) {
	for _, tc := range []struct {
		choice usage.Choice
		want   launch.Balance
	}{
		{usage.Choice{Outcome: usage.ChoiceKept, From: "work"}, launch.Balance{Outcome: launch.Kept, From: "work"}},
		{usage.Choice{Outcome: usage.ChoiceSwitched, From: "work", To: "perso"}, launch.Balance{Outcome: launch.Switched, From: "work", To: "perso"}},
		{usage.Choice{Outcome: usage.ChoiceNoQuota, From: "work"}, launch.Balance{Outcome: launch.Exhausted, From: "work"}},
	} {
		balanced := Accounts{Fallback: fixedFallback{choice: tc.choice}}
		if got := balanced.Balance(t.Context(), "banyan", "work"); got != tc.want {
			t.Fatalf("balance = %+v, want %+v", got, tc.want)
		}
	}
}

func TestAccountsSwitchOnlyWithTheAccountFallbackOn(t *testing.T) {
	if (Accounts{}).MaySwitch() {
		t.Fatal("accounts may switch although the account fallback is off")
	}
	if !(Accounts{Fallback: fixedFallback{}}).MaySwitch() {
		t.Fatal("accounts may not switch although the account fallback is on")
	}
}

func TestTheOwnKeyOfALinkedCallerIsLookedUpForTheVendor(t *testing.T) {
	keys := Accounts{Store: state.NewState(filepath.Join(t.TempDir(), "state.json")), Fallback: fixedFallback{vendor: "banyan"}}
	operator := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})

	if !keys.CallerHasOwnKey(operator, "banyan") {
		t.Fatal("the operator's own key is not found")
	}
	if keys.CallerHasOwnKey(operator, "cedar") {
		t.Fatal("a key of another vendor is taken for the asked one")
	}
	if keys.CallerHasOwnKey(t.Context(), "banyan") {
		t.Fatal("a caller nobody knows has a key of their own")
	}
}

var (
	errHere  = errors.New("no profile here")
	errThere = errors.New("no account there")
)

type refusingHosts struct{}

func (refusingHosts) CheckAccount(context.Context, string, string, string) error { return errThere }

func TestAnAccountIsLookedUpOnTheMachineThatRunsTheSession(t *testing.T) {
	checked := Accounts{
		Local: sessionstore.Profiles{Open: func() (accounts.Store, error) { return accounts.Store{}, errHere }},
		Hosts: refusingHosts{},
	}
	for host, want := range map[string]error{"": errHere, "box": errThere} {
		if err := checked.Check(t.Context(), host, "banyan", "perso"); !errors.Is(err, want) {
			t.Fatalf("on %q err = %v, want %v", host, err, want)
		}
	}
}
