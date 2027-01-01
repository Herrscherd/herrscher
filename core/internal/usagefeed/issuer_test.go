package usagefeed

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestASubscriptionAccountIsIssuedByItsLogin(t *testing.T) {
	if got := issuerOf(backendfixture.Kind, usage.AuthSubscription); got != backendfixture.LoginIssuer {
		t.Fatalf("subscription issuer = %q, want the login issuer %q", got, backendfixture.LoginIssuer)
	}
}

func TestAKeyAccountIsIssuedByItsToken(t *testing.T) {
	if got := issuerOf(backendfixture.Kind, usage.AuthKey); got != backendfixture.KeyIssuer {
		t.Fatalf("key issuer = %q, want the token issuer %q", got, backendfixture.KeyIssuer)
	}
}

func TestAnUndeclaredKindHasNoIssuer(t *testing.T) {
	if got := issuerOf("undeclared", usage.AuthKey); got != "" {
		t.Fatalf("undeclared issuer = %q", got)
	}
}

func TestFactsOfAnAccountCarryTheIssuerAndRenewal(t *testing.T) {
	renewed := time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC)
	facts := factsOf(&usage.AccountLimits{Auth: usage.AuthSubscription, Issuer: backendfixture.LoginIssuer, RenewedAt: renewed})
	if facts.Issuer != backendfixture.LoginIssuer || !facts.RenewedAt.Equal(renewed) {
		t.Fatalf("facts = %+v", facts)
	}
}
