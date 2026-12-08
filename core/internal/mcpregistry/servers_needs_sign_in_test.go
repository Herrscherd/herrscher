package mcpregistry

import (
	"fmt"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestServersServesNoServerWhoseFreshTokensNeedSignIn(t *testing.T) {
	store, keeper := probeRegistry(t, newProbeProvider(t, func(*probeProvider, string) {}))
	for i := range probedServers {
		name := fmt.Sprintf("s%d", i)
		marked := oauthflow.Tokens{AccessToken: "AT-" + name, RefreshToken: "RT", Expiry: time.Now().Add(time.Hour), NeedsSignIn: true}
		if err := (oauthflow.VaultStore{Dir: keeper.Dir}).Save(t.Context(), OAuthSlot(name), marked); err != nil {
			t.Fatal(err)
		}
	}
	if servers := serversWithin(t, store, keeper); len(servers) != 0 {
		t.Fatalf("Servers served %d servers whose fresh tokens need a sign in, want 0", len(servers))
	}
	for _, server := range store.SnapshotMCPServers() {
		if server.Status != state.MCPPending || server.Cause != CauseOAuthExpired {
			t.Fatalf("server %s is %v (%v), want pending (%v)", server.Name, server.Status, server.Cause, CauseOAuthExpired)
		}
	}
}
