package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func agentsWithRin(t *testing.T) (*agent.Store, string) {
	t.Helper()
	root := t.TempDir()
	store := agent.NewStore(root)
	if _, err := store.Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	return store, root
}

func TestTheProfileOfAnAgentReachesTheLaunch(t *testing.T) {
	store, _ := agentsWithRin(t)
	for _, err := range []error{
		store.SetModel("rin", "opal-5"),
		store.SetAccount("rin", "perso"),
		store.SetFallbackModel("rin", "cedar", "spruce-1"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	agents := launchAgents{store: store, log: discardLogger()}

	want := launch.Profile{Vendor: "banyan", Model: "opal-5", Account: "perso", FallbackVendor: "cedar", FallbackModel: "spruce-1"}
	if got, found := agents.Profile("rin"); !found || got != want {
		t.Fatalf("profile = %+v (found %v), want %+v", got, found, want)
	}
	if err := store.SetAccountFallback("rin", agent.SwitchOff); err != nil {
		t.Fatal(err)
	}
	want.KeepsAccount = true
	if got, _ := agents.Profile("rin"); got != want {
		t.Fatalf("profile = %+v, want the account kept: %+v", got, want)
	}
	if got, found := agents.Profile("bob"); found {
		t.Fatalf("an unknown agent has the profile %+v", got)
	}
}

func TestTheDefaultAgentReachesTheLaunchUnlessItCannotBeRead(t *testing.T) {
	store, root := agentsWithRin(t)
	agents := launchAgents{store: store, log: discardLogger()}
	if err := store.SetDefault("rin"); err != nil {
		t.Fatal(err)
	}
	if got := agents.InUse(); got != "rin" {
		t.Fatalf("default agent = %q, want rin", got)
	}
	if err := os.RemoveAll(filepath.Join(root, "rin")); err != nil {
		t.Fatal(err)
	}
	if got := agents.InUse(); got != "" {
		t.Fatalf("default agent = %q, want none once its home is gone", got)
	}
}

func TestTheBalanceOfTheAccountsReachesTheLaunch(t *testing.T) {
	cases := []struct {
		name  string
		reads map[contracts.ProfileName]limitRead
		want  launch.Balance
	}{
		{"quota left", map[contracts.ProfileName]limitRead{"work": {used: 10}, "perso": {used: 10}}, launch.Balance{Outcome: launch.Kept, From: "work"}},
		{"spent for another", map[contracts.ProfileName]limitRead{"work": {used: 100}, "perso": {used: 10}}, launch.Balance{Outcome: launch.Switched, From: "work", To: "perso"}},
		{"all spent", map[contracts.ProfileName]limitRead{"": {used: 100}, "work": {used: 100}, "perso": {used: 100}}, launch.Balance{Outcome: launch.Exhausted, From: "work"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			paying := payingAccounts(t, readsFrom(tc.reads), "work", "perso")
			accounts := launchAccounts{fallback: newAccountFallback(limitsReporter(paying, 0))}
			if got := accounts.Balance(t.Context(), backendfixture.Kind, "work"); got != tc.want {
				t.Fatalf("balance = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestEveryChoiceOfAccountHasItsLaunchOutcome(t *testing.T) {
	outcomes := map[usage.ChoiceOutcome]launch.Outcome{
		usage.ChoiceKept:     launch.Kept,
		usage.ChoiceSwitched: launch.Switched,
		usage.ChoiceNoQuota:  launch.Exhausted,
	}
	for choice, want := range outcomes {
		if got := launchOutcome(choice); got != want {
			t.Fatalf("launchOutcome(%v) = %v, want %v", choice, got, want)
		}
	}
}

func TestWithTheAccountFallbackOffASessionKeepsItsAccount(t *testing.T) {
	accounts := launchAccounts{store: state.NewState(filepath.Join(t.TempDir(), "state.json"))}
	if got, want := accounts.Balance(t.Context(), "banyan", "work"), (launch.Balance{Outcome: launch.Kept, From: "work"}); got != want {
		t.Fatalf("balance = %+v, want %+v", got, want)
	}
	if accounts.CallerHasOwnKey(WithLocalOperator(t.Context()), "banyan") {
		t.Fatal("a key was looked up although no account is ever balanced")
	}
}

func TestTheOwnKeyOfALinkedCallerIsLookedUpForTheVendor(t *testing.T) {
	fallback := &accountFallback{tokenDefault: func(_ context.Context, person, vendor string) bool {
		return person != "" && vendor == "banyan"
	}}
	accounts := launchAccounts{store: state.NewState(filepath.Join(t.TempDir(), "state.json")), fallback: fallback}
	operator := WithLocalOperator(t.Context())

	if !accounts.CallerHasOwnKey(operator, "banyan") {
		t.Fatal("the operator's own key is not found")
	}
	if accounts.CallerHasOwnKey(operator, "cedar") {
		t.Fatal("a key of another vendor is taken for the asked one")
	}
	if accounts.CallerHasOwnKey(t.Context(), "banyan") {
		t.Fatal("a caller nobody knows has a key of their own")
	}
}

func TestAnAccountIsLookedUpOnTheMachineThatRunsTheSession(t *testing.T) {
	registerBackendKinds(t, backendfixture.Kind)
	homeWithProfile(t, "perso")
	placer := placerWith(t, provisioned("build1"), "")
	accounts := launchAccounts{messages: clitext.NewMessages(), store: placer.st, placer: placer}

	if err := accounts.Check(t.Context(), "", backendfixture.Kind, "perso"); err != nil {
		t.Fatalf("a profile of this machine is refused: %v", err)
	}
	if err := accounts.Check(t.Context(), "", backendfixture.Kind, "absent"); err == nil {
		t.Fatal("a profile this machine does not have is accepted")
	}
	err := accounts.Check(t.Context(), "nowhere", backendfixture.Kind, "perso")
	if want := placer.CheckAccount(t.Context(), "nowhere", backendfixture.Kind, "perso"); err == nil || want == nil || err.Error() != want.Error() {
		t.Fatalf("err = %v, want the refusal of the placement: %v", err, want)
	}
}
