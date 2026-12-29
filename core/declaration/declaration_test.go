package declaration

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func register(t *testing.T, upstreams ...backend.UpstreamDeclaration) {
	t.Helper()
	previous := plugin.Default
	plugin.Default = plugin.Registry{}
	t.Cleanup(func() { plugin.Default = previous })
	for _, upstream := range upstreams {
		plugin.Default.Register(plugin.Plugin{
			Manifest: contracts.Manifest{Kind: "testbackend", Category: contracts.CategoryBackend},
			Declaration: &backend.Declaration{
				Login:    backend.LoginDeclaration{Command: []string{"testbackend"}, Form: backend.LoginBrowser},
				Gateway:  backend.GatewayEnv{Provider: "pool"},
				Upstream: upstream,
			},
		})
	}
}

func TestBackendsThatSendTheKeysOfOnePoolToTwoPlacesAreRefused(t *testing.T) {
	first := backend.UpstreamDeclaration{BaseURL: "https://one.example"}
	register(t, backend.UpstreamDeclaration{}, first, backend.UpstreamDeclaration{BaseURL: "https://two.example"})
	if err := ValidateDeclarations(); !errors.Is(err, ErrUpstreamConflict) {
		t.Fatalf("ValidateDeclarations = %v, want ErrUpstreamConflict", err)
	}
	register(t, backend.UpstreamDeclaration{}, first, first)
	if err := ValidateDeclarations(); err != nil {
		t.Fatalf("ValidateDeclarations = %v, want nil for backends that agree", err)
	}
	if got, declared := Upstream("pool"); !declared || got != first {
		t.Fatalf("Upstream = %+v, %v; want %+v", got, declared, first)
	}
}

func TestAPoolNoBackendOpensHasNoUpstream(t *testing.T) {
	register(t, backend.UpstreamDeclaration{})
	for _, provider := range []string{"", "pool", "other"} {
		if got, declared := Upstream(provider); declared {
			t.Errorf("Upstream(%q) = %+v, want none", provider, got)
		}
	}
}
