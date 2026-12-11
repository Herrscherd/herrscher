package declaration

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func register(t *testing.T, upstreams ...contracts.UpstreamDeclaration) {
	t.Helper()
	previous := contracts.Default
	contracts.Default = contracts.Registry{}
	t.Cleanup(func() { contracts.Default = previous })
	for _, upstream := range upstreams {
		contracts.Default.Register(contracts.Plugin{
			Manifest: contracts.Manifest{Kind: "testbackend", Category: contracts.CategoryBackend},
			Declaration: &contracts.BackendDeclaration{
				Login:    contracts.LoginDeclaration{Command: []string{"testbackend"}, Form: contracts.LoginBrowser},
				Gateway:  contracts.GatewayEnv{Provider: "pool"},
				Upstream: upstream,
			},
		})
	}
}

func TestBackendsThatSendTheKeysOfOnePoolToTwoPlacesAreRefused(t *testing.T) {
	first := contracts.UpstreamDeclaration{BaseURL: "https://one.example"}
	register(t, contracts.UpstreamDeclaration{}, first, contracts.UpstreamDeclaration{BaseURL: "https://two.example"})
	if err := ValidateDeclarations(); !errors.Is(err, ErrUpstreamConflict) {
		t.Fatalf("ValidateDeclarations = %v, want ErrUpstreamConflict", err)
	}
	register(t, contracts.UpstreamDeclaration{}, first, first)
	if err := ValidateDeclarations(); err != nil {
		t.Fatalf("ValidateDeclarations = %v, want nil for backends that agree", err)
	}
	if got, declared := Upstream("pool"); !declared || got != first {
		t.Fatalf("Upstream = %+v, %v; want %+v", got, declared, first)
	}
}

func TestAPoolNoBackendOpensHasNoUpstream(t *testing.T) {
	register(t, contracts.UpstreamDeclaration{})
	for _, provider := range []string{"", "pool", "other"} {
		if got, declared := Upstream(provider); declared {
			t.Errorf("Upstream(%q) = %+v, want none", provider, got)
		}
	}
}
