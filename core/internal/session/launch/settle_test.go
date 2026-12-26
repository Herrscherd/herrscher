package launch_test

import (
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

func onBanyan() launch.Runtime {
	return launch.Runtime{Cmd: "banyan", Vendor: "banyan"}
}

func rin() launch.Runtime {
	return launch.Runtime{Cmd: "banyan", Agent: "rin"}
}

func spent() *launchtest.World {
	world := twoVendors()
	world.Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Switched, From: "work", To: "perso"}}
	return world
}

func exhausted() *launchtest.World {
	world := twoVendors()
	world.Balances = map[string]launch.Balance{"banyan": {Outcome: launch.Exhausted, From: "work"}}
	return world
}

func withFallback(world *launchtest.World, vendor, model string) *launchtest.World {
	world.Profiles = map[string]launch.Profile{"rin": {Vendor: "banyan", FallbackVendor: vendor, FallbackModel: model}}
	return world
}

func settle(t *testing.T, world *launchtest.World, runtime launch.Runtime, payment launch.Payment) launch.Settlement {
	t.Helper()
	return chooserIn(world).Settle(t.Context(), runtime, payment)
}

func requireUntouched(t *testing.T, settled launch.Settlement, runtime launch.Runtime, account string) {
	t.Helper()
	if settled.Runtime != runtime || settled.Account != account || len(settled.Notices) != 0 {
		t.Fatalf("settled on %+v, want %+v paid by %q without a word", settled, runtime, account)
	}
}

func TestASpentAccountIsLeftForOneWithQuota(t *testing.T) {
	settled := settle(t, spent(), onBanyan(), launch.Payment{})
	if settled.Account != "perso" || settled.Runtime != onBanyan() {
		t.Fatalf("settled on %+v, want the same runtime paid by perso", settled)
	}
	requireNotice(t, settled, contracts.CodeAccountFallback, "the new session starts on perso: work has no quota left")
}

func TestASessionStaysOnItsAccountWhenNoneHasQuota(t *testing.T) {
	settled := settle(t, exhausted(), onBanyan(), launch.Payment{Planned: "work"})
	if settled.Account != "work" {
		t.Fatalf("account = %q, want the planned one kept", settled.Account)
	}
	requireNotice(t, settled, contracts.CodeAccountNoQuota, "no banyan account has quota left, the session keeps work")
}

func TestAnAccountWithQuotaIsKept(t *testing.T) {
	requireUntouched(t, settle(t, twoVendors(), onBanyan(), launch.Payment{Planned: "work"}), onBanyan(), "work")
}

func TestWithoutAccountSwitchingNoProviderIsAskedForItsQuota(t *testing.T) {
	world := spent()
	world.AccountsFixed = true

	requireUntouched(t, settle(t, world, onBanyan(), launch.Payment{Planned: "work"}), onBanyan(), "work")
	if len(world.Balanced) != 0 || len(world.Resolved) != 0 {
		t.Fatalf("balanced %v and resolved %v, want neither", world.Balanced, world.Resolved)
	}
}

func TestADeliberateChoiceOfAccountIsNeverBalanced(t *testing.T) {
	cases := []struct {
		name    string
		profile launch.Profile
		payment launch.Payment
	}{
		{"asked by the caller", launch.Profile{Vendor: "banyan"}, launch.Payment{Asked: "work", Planned: "work"}},
		{"set by the agent", launch.Profile{Vendor: "banyan", Account: "work"}, launch.Payment{Planned: "work"}},
		{"kept by the agent", launch.Profile{Vendor: "banyan", KeepsAccount: true}, launch.Payment{}},
		{"on another host", launch.Profile{Vendor: "banyan"}, launch.Payment{Host: "box"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := spent()
			world.Profiles = map[string]launch.Profile{"rin": tc.profile}
			requireUntouched(t, settle(t, world, rin(), tc.payment), rin(), tc.payment.Planned)
			if len(world.Balanced) != 0 {
				t.Fatalf("balanced %q, want nothing balanced", world.Balanced)
			}
		})
	}
}

func TestTheOwnKeyOfTheCallerPaysInsteadOfAnAccount(t *testing.T) {
	world := spent()
	world.OwnKey = true
	requireUntouched(t, settle(t, world, onBanyan(), launch.Payment{}), onBanyan(), "")
	if len(world.Balanced) != 0 {
		t.Fatalf("balanced %q, want nothing balanced", world.Balanced)
	}
}

func TestAReplacementAccountThatIsRefusedLeavesThePlannedOne(t *testing.T) {
	world := spent()
	world.CheckAccount = refusing("perso")
	requireUntouched(t, settle(t, world, onBanyan(), launch.Payment{Planned: "work"}), onBanyan(), "work")
	if want := []launchtest.Account{{Vendor: "banyan", Name: "perso"}}; !slices.Equal(world.Accounts, want) {
		t.Fatalf("checked %+v, want the replacement checked", world.Accounts)
	}
}

func TestAnUnresolvedVendorLeavesThePlannedAccount(t *testing.T) {
	world := spent()
	world.Unresolved = errors.New("vendor unresolved")
	requireUntouched(t, settle(t, world, onBanyan(), launch.Payment{Planned: "work"}), onBanyan(), "work")
}

func TestASpentQuotaMovesTheSessionToTheFallbackModelOfItsAgent(t *testing.T) {
	settled := settle(t, withFallback(exhausted(), "cedar", "gw-cedar-1"), rin(), launch.Payment{})
	want := rin()
	want.Vendor, want.Model = "cedar", "gw-cedar-1"
	if settled.Runtime != want {
		t.Fatalf("runtime = %+v, want %+v", settled.Runtime, want)
	}
	requireNotice(t, settled, contracts.CodeAccountNoQuota, "no banyan account has quota left, the session keeps work")
}

func TestAFallbackModelTheDaemonWouldRefuseIsNotTaken(t *testing.T) {
	disabled := withFallback(exhausted(), "cedar", "gw-cedar-1")
	disabled.Disabled = []string{"cedar"}
	unreadable := withFallback(exhausted(), "cedar", "gw-cedar-1")
	unreadable.ConfigErr = errConfigUnreadable
	cases := map[string]*launchtest.World{
		"its vendor is disabled":          disabled,
		"the configuration is unreadable": unreadable,
		"its vendor does not serve it":    withFallback(exhausted(), "cedar", "gw-banyan-opal-5"),
	}
	for name, world := range cases {
		t.Run(name, func(t *testing.T) {
			if settled := settle(t, world, rin(), launch.Payment{}); settled.Runtime != rin() {
				t.Fatalf("runtime = %+v, want the agent's own kept", settled.Runtime)
			}
		})
	}
}

func TestAVendorThatIsDownIsLeftForTheFallbackModelOfTheAgent(t *testing.T) {
	world := withFallback(twoVendors(), "cedar", "gw-cedar-1")
	world.Down = []string{"banyan"}
	settled := settle(t, world, rin(), launch.Payment{})
	want := rin()
	want.Vendor, want.Model = "cedar", "gw-cedar-1"
	if settled.Runtime != want {
		t.Fatalf("runtime = %+v, want %+v", settled.Runtime, want)
	}
	if len(settled.Notices) != 1 || settled.Notices[0].Code != contracts.CodeAgentVendorDown {
		t.Fatalf("notices = %+v, want the outage told", settled.Notices)
	}
}

func TestAnAgentKeepsItsModelWhenLeavingWouldNotHelp(t *testing.T) {
	cases := []struct {
		name          string
		down          []string
		vendor, model string
		host          string
	}{
		{"its vendor is up", nil, "cedar", "gw-cedar-1", ""},
		{"the fallback is on the same vendor", []string{"banyan"}, "", "gw-banyan-hazel-5", ""},
		{"the outage is not on the host of the session", []string{"banyan"}, "cedar", "gw-cedar-1", "box"},
		{"the fallback vendor does not serve the model", []string{"banyan"}, "cedar", "gw-banyan-hazel-5", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := withFallback(twoVendors(), tc.vendor, tc.model)
			world.Down = tc.down
			requireUntouched(t, settle(t, world, rin(), launch.Payment{Host: tc.host}), rin(), "")
		})
	}
}

func TestAFallbackVendorThatIsDownTooIsTold(t *testing.T) {
	world := withFallback(twoVendors(), "cedar", "gw-cedar-1")
	world.Down = []string{"banyan", "cedar"}
	settled := settle(t, world, rin(), launch.Payment{})
	if settled.Runtime != rin() {
		t.Fatalf("runtime = %+v, want the agent's own kept", settled.Runtime)
	}
	if len(settled.Notices) != 1 || settled.Notices[0].Code != contracts.CodeAgentFallbackDown {
		t.Fatalf("notices = %+v, want both outages told", settled.Notices)
	}
}

func TestAMovedAccountIsToldBeforeAnOutage(t *testing.T) {
	world := withFallback(spent(), "cedar", "gw-cedar-1")
	world.Down = []string{"banyan"}
	settled := settle(t, world, rin(), launch.Payment{})
	codes := make([]contracts.Code, 0, len(settled.Notices))
	for _, notice := range settled.Notices {
		codes = append(codes, notice.Code)
	}
	if want := []contracts.Code{contracts.CodeAccountFallback, contracts.CodeAgentVendorDown}; !slices.Equal(codes, want) {
		t.Fatalf("notices = %v, want %v", codes, want)
	}
	if settled.Account != "perso" || settled.Runtime.Vendor != "cedar" {
		t.Fatalf("settled on %+v, want perso on cedar", settled)
	}
}
