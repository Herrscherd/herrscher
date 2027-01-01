package memorylink

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type stubMem struct{ memory.Memory }

func TestResolverLocalReturnsFactoryObject(t *testing.T) {
	want := &stubMem{}
	r := testResolver(t, false, "")
	got, _, err := r.Memory(context.Background(),
		[]plugin.Plugin{{
			Manifest: contracts.Manifest{Kind: "notebook", Category: contracts.CategoryMemory},
			Memory:   func(context.Context, contracts.PluginConfig) (memory.Memory, error) { return want, nil },
		}},
		func(string) string { return "" })
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != want {
		t.Fatalf("local resolve must return the factory object, got %v", got)
	}
}
