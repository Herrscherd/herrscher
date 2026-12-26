package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
)

func TestTheAgentReadingNamesWhatTheListSays(t *testing.T) {
	native := accountlist.Account{Vendor: backendfixture.Kind, Name: contracts.NativeProfile, State: accountlist.Connected}
	perso := accountlist.Account{Vendor: backendfixture.Kind, Name: "perso", Default: true, State: accountlist.Disconnected}
	work := accountlist.Account{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected}
	for _, tc := range []struct {
		name      string
		listed    accountlist.List
		account   string
		named     string
		installed *bool
		available *bool
	}{
		{"the default account of the vendor is connected", accountlist.List{native, work}, "", contracts.NativeProfile, boolPtr(true), boolPtr(true)},
		{"the default account is disconnected", accountlist.List{native, perso}, "", "perso", boolPtr(true), boolPtr(false)},
		{"the native login is named", accountlist.List{native, perso}, contracts.NativeProfile, contracts.NativeProfile, boolPtr(true), boolPtr(true)},
		{"a named account that is not listed", accountlist.List{native, perso}, "absent", "absent", boolPtr(true), boolPtr(false)},
		{"a state that cannot be read", accountlist.List{{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Unknown}}, "work", "work", nil, nil},
		{"no account of the vendor was read", accountlist.List{}, "", "", nil, boolPtr(false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent := agentReading(relocation.Session{Backend: backendfixture.Kind, Account: tc.account}, tc.listed)
			if agent.Name != backendfixture.Kind || agent.Account != tc.named {
				t.Fatalf("agent = %+v, want the vendor and account %q", agent, tc.named)
			}
			if !sameFlag(agent.Installed, tc.installed) || !sameFlag(agent.AccountAvailable, tc.available) {
				t.Fatalf("agent = %+v, want installed %v and available %v", agent, tc.installed, tc.available)
			}
		})
	}
}

func boolPtr(value bool) *bool {
	return &value
}

func sameFlag(got, want *bool) bool {
	if got == nil || want == nil {
		return got == want
	}
	return *got == *want
}
