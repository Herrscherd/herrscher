package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/health"
)

type displayIdentity struct {
	name, logo string
}

func registerForIdentity(t *testing.T, plugin contracts.Plugin) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(plugin)
}

func homeDeclaration() *contracts.BackendDeclaration {
	return &contracts.BackendDeclaration{Home: contracts.HomeDeclaration{Env: "BACKEND_ONE_HOME", Dir: ".backend-one"}}
}

func TestGatewayCheckCarriesTheDeclaredIdentity(t *testing.T) {
	tests := []struct {
		name   string
		plugin contracts.Plugin
		want   displayIdentity
	}{
		{
			name:   "declared",
			plugin: contracts.Plugin{Manifest: contracts.Manifest{Kind: "gateway-one", DisplayName: "Gateway One", Logo: "gateway-one", Category: contracts.CategoryGateway}},
			want:   displayIdentity{name: "Gateway One", logo: "gateway-one"},
		},
		{
			name:   "undeclared",
			plugin: contracts.Plugin{Manifest: contracts.Manifest{Kind: "gateway-one", Category: contracts.CategoryGateway}},
			want:   displayIdentity{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registerForIdentity(t, tt.plugin)
			probes := gatewayProbes(healthInputs{})
			if len(probes) != 1 {
				t.Fatalf("probes = %d, want 1", len(probes))
			}
			if got := (displayIdentity{name: probes[0].Check.DisplayName, logo: probes[0].Check.Logo}); got != tt.want {
				t.Fatalf("identity = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func vendorAndProfileChecks(t *testing.T, probes []health.Probe) map[string]health.Check {
	t.Helper()
	checks := make(map[string]health.Check, len(probes))
	for index := range probes {
		checks[string(probes[index].Check.Account)] = probes[index].Check
	}
	vendor, hasVendor := checks[""]
	account, hasAccount := checks["work"]
	if !hasVendor || !hasAccount {
		t.Fatalf("checks = %v, want the vendor check and the work profile check", checks)
	}
	return map[string]health.Check{"vendor": vendor, "profile": account}
}

func TestBackendChecksCarryTheDeclaredIdentity(t *testing.T) {
	tests := []struct {
		name   string
		plugin contracts.Plugin
		want   displayIdentity
	}{
		{
			name:   "declared",
			plugin: contracts.Plugin{Manifest: contracts.Manifest{Kind: "backend-one", DisplayName: "Backend One", Logo: "backend-one", Category: contracts.CategoryBackend}, Declaration: homeDeclaration()},
			want:   displayIdentity{name: "Backend One", logo: "backend-one"},
		},
		{
			name:   "undeclared",
			plugin: contracts.Plugin{Manifest: contracts.Manifest{Kind: "backend-one", Category: contracts.CategoryBackend}, Declaration: homeDeclaration()},
			want:   displayIdentity{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registerForIdentity(t, tt.plugin)
			store := accounts.Store{Root: t.TempDir()}
			if _, err := store.Create("backend-one", "work"); err != nil {
				t.Fatalf("create profile: %v", err)
			}
			for label, check := range vendorAndProfileChecks(t, backendProbes(healthInputs{accounts: store})) {
				if got := (displayIdentity{name: check.DisplayName, logo: check.Logo}); got != tt.want {
					t.Fatalf("%s identity = %+v, want %+v", label, got, tt.want)
				}
			}
		})
	}
}
