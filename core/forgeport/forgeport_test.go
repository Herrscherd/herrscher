package forgeport

import (
	"context"
	"errors"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const testKind = "forgeport-test-fake"

type stubForge struct {
	forge.Forge

	host contracts.ForgeHost
}

func TestMain(m *testing.M) {
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: testKind, Category: contracts.CategoryForge},
		Forge: func(_ context.Context, _ contracts.PluginConfig, host contracts.ForgeHost, _ forge.Credentials) (forge.Forge, error) {
			return stubForge{host: host}, nil
		},
	})
	os.Exit(m.Run())
}

type noCreds struct{}

func (noCreds) Token(context.Context, contracts.ForgeHost) (forge.Token, error) {
	return forge.Token{}, forge.ErrNotConnected
}

func (noCreds) Invalidate(context.Context, contracts.ForgeHost) {}

func TestOpenUnregisteredKindMatchesErrNoPlugin(t *testing.T) {
	_, err := Open(context.Background(), "no-such-forge", contracts.ForgeHost{}, noCreds{})
	if !errors.Is(err, ErrNoPlugin) {
		t.Fatalf("err = %v, want ErrNoPlugin", err)
	}
}

func TestOpenBuildsTheRegisteredForgeForTheHost(t *testing.T) {
	host, err := contracts.ParseForgeHost("example.test")
	if err != nil {
		t.Fatal(err)
	}
	codeForge, err := Open(context.Background(), testKind, host, noCreds{})
	if err != nil {
		t.Fatal(err)
	}
	stub, ok := codeForge.(stubForge)
	if !ok {
		t.Fatalf("forge = %T, want stubForge", codeForge)
	}
	if stub.host != host {
		t.Fatalf("host = %v, want %v", stub.host, host)
	}
}
