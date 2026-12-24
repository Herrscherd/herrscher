package forgeport

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func registerForges(t *testing.T, plugins ...contracts.Plugin) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	for i := range plugins {
		contracts.Register(plugins[i])
	}
}

func forgePlugin(kind string, declaration *contracts.ForgeDeclaration, factory contracts.ForgeFactory) contracts.Plugin {
	return contracts.Plugin{
		Manifest:         contracts.Manifest{Kind: kind, Category: contracts.CategoryForge},
		ForgeDeclaration: declaration,
		Forge:            factory,
	}
}

func TestSoleForgeDescribesTheOnlyForgeRegistered(t *testing.T) {
	declaration := &contracts.ForgeDeclaration{IdentityKey: "one.user"}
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
		forgePlugin("one", &contracts.ForgeDeclaration{IdentityKey: "one.user"}, nil),
		forgePlugin("two", &contracts.ForgeDeclaration{IdentityKey: "two.user"}, nil),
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
	factoryOf := func(kind string) contracts.ForgeFactory {
		return func(context.Context, contracts.PluginConfig, contracts.ForgeHost, contracts.ForgeCredentials) (contracts.Forge, error) {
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
