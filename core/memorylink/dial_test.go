package memorylink

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	transport "github.com/Herrscherd/herrscher-transport"
)

func TestResolverRemoteMemoryDials(t *testing.T) {
	natsURL, key := startRemoteMemory(t, recordingMem{})

	r := testResolver(t, true, natsURL)
	r.announceKey = key
	r.settle = quickSettle
	mem, _, err := r.Memory(context.Background(),
		[]plugin.Plugin{{
			Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
			Memory:   func(context.Context, contracts.PluginConfig) (memory.Memory, error) { return &stubMem{}, nil },
		}},
		func(string) string { return "" })
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}
	if err := mem.Record(context.Background(), memory.Node{Key: "k"}); err != nil {
		t.Fatalf("proxy Record over remote: %v", err)
	}
}

type recordingMem struct{ memory.Memory }

func (recordingMem) Record(context.Context, memory.Node) error { return nil }
func (recordingMem) Close() error                              { return nil }

func testAnnounceKey(t *testing.T) transport.AnnounceKey {
	t.Helper()
	key, err := transport.ParseAnnounceKey([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("announce key: %v", err)
	}
	return key
}
