package host

import (
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const localInstance, farInstance = "memory-0", "memory-far"

func vaultHolding(key string) *fakeMemory {
	return &fakeMemory{nodes: map[string]contracts.Node{key: {Key: key, Kind: contracts.KindSkill}}}
}

func TestTwoAnnouncedMemoriesAreRefused(t *testing.T) {
	natsURL := startNATS(t)
	defer announceMemoryAs(t, natsURL, localInstance, vaultHolding("skill/local"))()
	defer announceMemoryAs(t, natsURL, farInstance, vaultHolding("skill/far"))()
	resolver := newResolver(clitext.NewMessages(), true, natsURL)
	resolver.SetAnnounceKey(testAnnounceKey(t))
	resolver.SetLogger(slog.New(slog.DiscardHandler))
	mem, _, err := resolver.Memory(t.Context(), remotePlugin(), func(string) string { return "" })
	if err == nil {
		defer obs.LogCleanup(mem.Close())
		t.Fatalf("resolved %q without a word on the other memory", firstKey(t.Context(), t, mem))
	}
}
