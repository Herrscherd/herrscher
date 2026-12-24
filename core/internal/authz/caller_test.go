package authz

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAVerifiedPrincipalComesBackWhole(t *testing.T) {
	ctx := WithPrincipal(t.Context(), SessionPrincipal("work"))
	if got := PrincipalFrom(ctx); got.Session != "work" || got.OnlyClaimed() || !Verified(ctx) {
		t.Errorf("principal = %+v, verified = %t", got, Verified(ctx))
	}
	if got := contracts.PrincipalFrom(ctx); got != SessionPrefix+"work" {
		t.Errorf("plugins read %q, want the same principal", got)
	}
}

func TestAReservedIDWithoutVerificationIsOnlyClaimed(t *testing.T) {
	for _, id := range []string{LocalPrincipal, SessionPrefix + "work", DevicePrefix + "phone"} {
		ctx := contracts.WithPrincipal(t.Context(), id)
		got := PrincipalFrom(ctx)
		if !got.OnlyClaimed() || got.ID == id || got.Session != "" || Verified(ctx) {
			t.Errorf("%s came back as %+v, verified = %t", id, got, Verified(ctx))
		}
	}
}

func TestAChatPrincipalKeepsItsID(t *testing.T) {
	got := PrincipalFrom(contracts.WithPrincipal(t.Context(), "chat:1"))
	if got.ID != "chat:1" || got.OnlyClaimed() {
		t.Errorf("principal = %+v", got)
	}
}

func TestCallerTokenIsEmptyUntilPresented(t *testing.T) {
	if got := CallerToken(t.Context()); got != "" {
		t.Errorf("token = %q, want none", got)
	}
	if got := CallerToken(WithCallerToken(t.Context(), "abc")); got != "abc" {
		t.Errorf("token = %q, want abc", got)
	}
}
