package host

import (
	"encoding/json"
	"testing"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestTheNativeLoginIsKeyedByItsProfileName(t *testing.T) {
	key := accountKeyOf(&usage.AccountLimits{Vendor: backendfixture.Kind})
	if key != (accountlist.Key{Vendor: backendfixture.Kind, Name: contracts.NativeProfile}) {
		t.Fatalf("native key = %+v", key)
	}
}

func TestANamedAccountIsKeyedByItsName(t *testing.T) {
	key := accountKeyOf(&usage.AccountLimits{Vendor: backendfixture.Kind, Account: "work"})
	if key != (accountlist.Key{Vendor: backendfixture.Kind, Name: "work"}) {
		t.Fatalf("named key = %+v", key)
	}
}

func TestFactsOfAKeyAccountCarryTheHintAndTheCount(t *testing.T) {
	facts := factsOf(&usage.AccountLimits{
		Auth:     usage.AuthKey,
		Status:   usage.LimitsReady,
		Plan:     "max",
		KeyHint:  "sk-ant…1234",
		Projects: []string{"a", "b"},
	})
	if facts.AuthMode != accountlist.AuthKey || facts.Status != accountlist.LimitsReady || facts.Plan != "max" || facts.KeyHint != "sk-ant…1234" {
		t.Fatalf("facts = %+v", facts)
	}
	if facts.ProjectCount == nil || *facts.ProjectCount != 2 {
		t.Fatalf("project count = %v", facts.ProjectCount)
	}
}

func TestFactsOfAnAccountWithNoSessionsCountZeroProjects(t *testing.T) {
	facts := factsOf(&usage.AccountLimits{Auth: usage.AuthSubscription})
	if facts.ProjectCount == nil || *facts.ProjectCount != 0 {
		t.Fatalf("project count = %v, want a known zero", facts.ProjectCount)
	}
	if facts.KeyHint != "" {
		t.Fatalf("subscription account carries a key hint %q", facts.KeyHint)
	}
}

func TestFactsOfAnUnreadAccountLeaveStatusAndModeEmpty(t *testing.T) {
	facts := factsOf(&usage.AccountLimits{})
	if facts.Status != "" || facts.AuthMode != "" {
		t.Fatalf("unread account facts = %+v, want empty status and mode", facts)
	}
}

func TestKnownAccountFactsAreNilWithoutAReporter(t *testing.T) {
	if knownAccountFacts(nil) != nil {
		t.Fatal("knownAccountFacts(nil) is not nil")
	}
}

func TestEveryUsageStatusAndAuthModeNameIsKeptByTheListing(t *testing.T) {
	for status := usage.LimitsStatus(1); status.String() != ""; status++ {
		assertKept(t, "status", status.String(), accountlist.Facts{Status: accountlist.LimitsStatus(status.String())})
	}
	for mode := usage.AuthMode(1); mode.String() != ""; mode++ {
		assertKept(t, "authMode", mode.String(), accountlist.Facts{AuthMode: accountlist.AuthMode(mode.String())})
	}
}

func assertKept(t *testing.T, field, name string, facts accountlist.Facts) {
	t.Helper()
	printed, err := json.Marshal(accountlist.List{{Vendor: backendfixture.Kind, Name: "work", State: accountlist.Connected, Facts: facts}})
	if err != nil {
		t.Fatal(err)
	}
	read, err := accountlist.Parse(printed)
	if err != nil || len(read) != 1 {
		t.Fatalf("Parse = %+v, %v", read, err)
	}
	kept := read[0].Facts
	if field == "status" && string(kept.Status) != name || field == "authMode" && string(kept.AuthMode) != name {
		t.Fatalf("%s %q dropped by the listing: %+v", field, name, kept)
	}
}

func TestAccountListIsOperatorOnly(t *testing.T) {
	facts, ok := realRegistry(t).Index().Mounted([]string{terminalcmd.FamilyAccount, verbList})
	if !ok || facts.Role != contracts.RoleOperator {
		t.Fatalf("account list mounted %v with role %v, want the operator role only", ok, facts.Role)
	}
}
