package host

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	contracts "github.com/Herrscherd/herrscher-contracts"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestResolverRemoteMemoryDials(t *testing.T) {
	natsURL, key := startRemoteMemory(t, recordingMem{})

	r := NewResolver(clitext.NewMessages(), true, natsURL)
	r.SetAnnounceKey(key)
	mem, _, err := r.Memory(context.Background(),
		[]contracts.Plugin{{
			Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
			Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return &stubMem{}, nil },
		}},
		func(string) string { return "" })
	if err != nil {
		t.Fatalf("remote resolve: %v", err)
	}
	if err := mem.Record(context.Background(), contracts.Node{Key: "k"}); err != nil {
		t.Fatalf("proxy Record over remote: %v", err)
	}
}

type recordingMem struct{ contracts.Memory }

func (recordingMem) Record(context.Context, contracts.Node) error { return nil }
func (recordingMem) Close() error                                 { return nil }

func serveSkeleton(t *testing.T, server *grpc.Server, registerSkeleton func(*transport.PluginRouter) error) {
	t.Helper()
	router, err := transport.NewPluginRouter(server)
	if err != nil {
		t.Fatalf("new plugin router: %v", err)
	}
	if err := registerSkeleton(router); err != nil {
		t.Fatalf("register skeleton: %v", err)
	}
}

func testAnnounceKey(t *testing.T) transport.AnnounceKey {
	t.Helper()
	key, err := transport.ParseAnnounceKey([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("announce key: %v", err)
	}
	return key
}
