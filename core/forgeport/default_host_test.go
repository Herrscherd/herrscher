package forgeport

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestDefaultHostIsEmptyWhenNoConnectorNamesOne(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: testKind, Category: contracts.CategoryForge},
	})
	fake := connectorstest.New(t, testKind)
	contracts.Register(contracts.Plugin{Connector: fake.Connector()})

	if got := DefaultHost(); got != "" {
		t.Fatalf("DefaultHost() = %q, want empty when no connector names a default host", got)
	}
}

func TestDefaultHostIsTheConnectorsDefaultHost(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: testKind, Category: contracts.CategoryForge},
	})
	fake := connectorstest.New(t, testKind)
	fake.UseKeyedHost("forge.example.test")
	contracts.Register(contracts.Plugin{Connector: fake.Connector()})

	if got := DefaultHost(); got != "forge.example.test" {
		t.Fatalf("DefaultHost() = %q, want the connector's default host", got)
	}
}
