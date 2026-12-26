package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestTheNativeLoginIsKeyedByItsProfileName(t *testing.T) {
	key := accountKeyOf(&usage.AccountLimits{Vendor: "claude"})
	if key != (accountlist.Key{Vendor: "claude", Name: contracts.NativeProfile}) {
		t.Fatalf("native key = %+v", key)
	}
}

func TestANamedAccountIsKeyedByItsName(t *testing.T) {
	key := accountKeyOf(&usage.AccountLimits{Vendor: "claude", Account: "work"})
	if key != (accountlist.Key{Vendor: "claude", Name: "work"}) {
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
