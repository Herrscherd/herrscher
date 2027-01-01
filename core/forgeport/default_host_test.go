package forgeport

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestDefaultHostIsEmptyWhenNoConnectorNamesOne(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: testKind, Category: contracts.CategoryForge},
	})
	fake := connectorstest.New(t, testKind)
	plugin.Register(plugin.Plugin{Connector: fake.Connector()})

	if got := DefaultHost(); got != "" {
		t.Fatalf("DefaultHost() = %q, want empty when no connector names a default host", got)
	}
}

func TestDefaultHostIsTheConnectorsDefaultHost(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: testKind, Category: contracts.CategoryForge},
	})
	fake := connectorstest.New(t, testKind)
	fake.UseKeyedHost("forge.example.test")
	plugin.Register(plugin.Plugin{Connector: fake.Connector()})

	if got := DefaultHost(); got != "forge.example.test" {
		t.Fatalf("DefaultHost() = %q, want the connector's default host", got)
	}
}
