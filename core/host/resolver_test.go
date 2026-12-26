package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type stubMem struct{ contracts.Memory }

func TestResolverLocalReturnsFactoryObject(t *testing.T) {
	want := &stubMem{}
	r := NewResolver(clitext.NewMessages(), false, "")
	got, _, err := r.Memory(context.Background(),
		[]contracts.Plugin{{
			Manifest: contracts.Manifest{Kind: "notebook", Category: contracts.CategoryMemory},
			Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return want, nil },
		}},
		func(string) string { return "" })
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != want {
		t.Fatalf("local resolve must return the factory object, got %v", got)
	}
}
