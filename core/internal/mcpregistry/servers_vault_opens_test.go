package mcpregistry

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

type countingStore struct {
	oauthflow.Store

	opens *atomic.Int32
}

func (s countingStore) Load(ctx context.Context, slot string) (oauthflow.Tokens, error) {
	s.opens.Add(1)
	return s.Store.Load(ctx, slot)
}

func TestServersOpensTheVaultOnceWhateverTheNumberOfOAuthServers(t *testing.T) {
	store, keeper := probeRegistry(t, newProbeProvider(t, func(*probeProvider, string) {}))
	var opens atomic.Int32
	read := keeper.read
	keeper.read = func(ctx context.Context, dir string, names []string) (map[string]string, error) {
		opens.Add(1)
		return read(ctx, dir, names)
	}
	keeper.store = countingStore{Store: keeper.store, opens: &opens}
	servers := serversWithin(t, store, keeper)
	if len(servers) != probedServers {
		t.Fatalf("Servers returned %d servers, want %d", len(servers), probedServers)
	}
	if got := opens.Load(); got != 1 {
		t.Fatalf("Servers opened the vault %d times for %d OAuth servers, want 1", got, probedServers)
	}
}
