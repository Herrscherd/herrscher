package forgeport

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func registerForges(t *testing.T, plugins ...plugin.Plugin) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for i := range plugins {
		plugin.Register(plugins[i])
	}
}

func forgePlugin(kind string, declaration *forge.Declaration, factory plugin.ForgeFactory) plugin.Plugin {
	return plugin.Plugin{
		Manifest:         contracts.Manifest{Kind: kind, Category: contracts.CategoryForge},
		ForgeDeclaration: declaration,
		Forge:            factory,
	}
}

func TestSoleForgeDescribesTheOnlyForgeRegistered(t *testing.T) {
	declaration := &forge.Declaration{IdentityKey: "one.user"}
	registerForges(t, forgePlugin("one", declaration, nil))

	if Family() != "one" {
		t.Fatalf("Family() = %q, want the only forge kind", Family())
	}
	if Declaration() != declaration {
		t.Fatalf("Declaration() is not the only forge's declaration")
	}
	if IdentityKey() != "one.user" {
		t.Fatalf("IdentityKey() = %q, want the only forge's key", IdentityKey())
	}
}

func TestSeveralForgesAnswerNoFamilyNoDeclarationAndNoHost(t *testing.T) {
	registerForges(
		t,
		forgePlugin("one", &forge.Declaration{IdentityKey: "one.user"}, nil),
		forgePlugin("two", &forge.Declaration{IdentityKey: "two.user"}, nil),
	)

	if Family() != "" {
		t.Fatalf("Family() = %q, want empty with several forges", Family())
	}
	if Declaration() != nil {
		t.Fatalf("Declaration() is set with several forges, want nil so no forge is picked by order")
	}
	if IdentityKey() != "" {
		t.Fatalf("IdentityKey() = %q, want empty with several forges", IdentityKey())
	}
	if DefaultHost() != "" {
		t.Fatalf("DefaultHost() = %q, want empty with several forges", DefaultHost())
	}
}

func TestSeveralForgesOpenTheForgeOfTheRequestedKind(t *testing.T) {
	var opened string
	factoryOf := func(kind string) plugin.ForgeFactory {
		return func(context.Context, contracts.PluginConfig, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
			opened = kind
			return nil, context.Canceled
		}
	}
	registerForges(
		t,
		forgePlugin("one", nil, factoryOf("one")),
		forgePlugin("two", nil, factoryOf("two")),
	)

	_, err := Open(t.Context(), "two", contracts.ForgeHost{}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Open(two) = %v, want the factory of two", err)
	}
	if opened != "two" {
		t.Fatalf("Open(two) built %q, want two", opened)
	}
}
