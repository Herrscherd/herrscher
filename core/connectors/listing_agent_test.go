package connectors

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func TestAnAgentListingCarriesTheTokenFlags(t *testing.T) {
	provider := newFakeOAuthProvider(t)
	_, service, store := oauthService(t, provider)
	service = service.WithTokenStore(unreadableSlot{memoryTokens: store, slot: service.tokenSlot("broken")})
	agents := map[string]Access{"agent-a": AccessRead}
	for _, name := range []string{"gated", "broken", "fine"} {
		instance := oauthInstance(name)
		instance.Agents = agents
		if err := service.Catalog().Add(t.Context(), instance, nil, ""); err != nil {
			t.Fatalf("Add(%s): %v", name, err)
		}
	}
	if err := store.Save(t.Context(), service.tokenSlot("gated"), oauthflow.Tokens{AccessToken: "old", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour), NeedsSignIn: true}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Save(t.Context(), service.tokenSlot("fine"), oauthflow.Tokens{AccessToken: "live", RefreshToken: oauthRefresh, Expiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	listed, err := service.Visible(t.Context(), Caller{Agent: "agent-a"})
	if err != nil {
		t.Fatalf("Visible for an agent: %v", err)
	}
	seen := make(map[string]Listing)
	for _, listing := range listed {
		seen[listing.Name] = listing
	}
	if len(seen) != 3 {
		t.Fatalf("Visible = %+v, want the three instances the agent reads", listed)
	}
	if !seen["gated"].NeedsReconnect || seen["gated"].TokensUnreadable || seen["gated"].Default != AccessRead {
		t.Fatalf("gated = %+v, want to reconnect with its own read access", seen["gated"])
	}
	if !seen["broken"].TokensUnreadable || seen["broken"].NeedsReconnect {
		t.Fatalf("broken = %+v, want unreadable and not to reconnect", seen["broken"])
	}
	if seen["fine"].NeedsReconnect || seen["fine"].TokensUnreadable {
		t.Fatalf("fine = %+v, want no flag", seen["fine"])
	}
}
