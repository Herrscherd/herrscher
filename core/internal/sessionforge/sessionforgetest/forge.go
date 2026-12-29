package sessionforgetest

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

// ForgeKind is the kind of the forge RegisterForge declares.
const ForgeKind = "testforge"

const forgeAddress = "forge.example.test"

var errForgeNotDialled = errors.New("test forge is not dialled")

// RegisterForgeHost declares the test forge at the host of the fake one, for as long as the test runs.
func RegisterForgeHost(tb testing.TB) {
	tb.Helper()
	fake := connectorstest.New(tb, ForgeKind)
	fake.UseKeyedHost(forgeAddress)
	RegisterForge(tb, fake)
}

// RegisterForge declares the test forge with the connector of fake, for as long as the test runs. Nothing dials it: a
// test gives its desk the forge to open.
func RegisterForge(tb testing.TB, fake *connectorstest.Fake) {
	tb.Helper()
	saved := plugin.Default
	tb.Cleanup(func() { plugin.Default = saved })
	var kept plugin.Registry
	plugins := saved.Plugins()
	for index := range plugins {
		if plugins[index].Manifest.Kind != ForgeKind {
			kept.Register(plugins[index])
		}
	}
	plugin.Default = kept
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: ForgeKind, Category: contracts.CategoryForge},
		Forge: func(context.Context, contracts.PluginConfig, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
			return nil, errForgeNotDialled
		},
		ForgeDeclaration: &forge.Declaration{IdentityKey: ForgeKind + ".user"},
		Connector:        fake.Connector(),
	})
}

// Opener returns what a desk opens a forge with when it always gets client.
func Opener(client forge.Forge) func(context.Context, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
	return func(context.Context, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
		return client, nil
	}
}
