package authz

import "testing"

func TestAGatewayIdentityNamesItsGateway(t *testing.T) {
	gateway, named := GatewayOf(Principal{ID: "alpha:42"})
	if !named || gateway != "alpha" {
		t.Fatalf("GatewayOf = %q, %v, want alpha, true", gateway, named)
	}
}

func TestAReservedIdentityNamesNoGateway(t *testing.T) {
	if gateway, named := GatewayOf(Principal{ID: "session:rin"}); named {
		t.Fatalf("GatewayOf = %q, want no gateway", gateway)
	}
}

func TestAClaimedIdentityNamesNoGateway(t *testing.T) {
	if gateway, named := GatewayOf(Principal{ID: "unverified:alpha:42"}); named {
		t.Fatalf("GatewayOf = %q, want no gateway", gateway)
	}
}
