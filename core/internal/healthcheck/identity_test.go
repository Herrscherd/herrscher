package healthcheck

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/health"
)

type displayIdentity struct {
	name, logo string
}

func homeDeclaration() *backend.Declaration {
	return &backend.Declaration{Home: backend.HomeDeclaration{Env: "BACKEND_ONE_HOME", Dir: ".backend-one"}}
}

func TestGatewayCheckCarriesTheDeclaredIdentity(t *testing.T) {
	tests := []struct {
		name   string
		plugin plugin.Plugin
		want   displayIdentity
	}{
		{
			name:   "declared",
			plugin: plugin.Plugin{Manifest: contracts.Manifest{Kind: "gateway-one", DisplayName: "Gateway One", Logo: "gateway-one", Category: contracts.CategoryGateway}},
			want:   displayIdentity{name: "Gateway One", logo: "gateway-one"},
		},
		{
			name:   "undeclared",
			plugin: plugin.Plugin{Manifest: contracts.Manifest{Kind: "gateway-one", Category: contracts.CategoryGateway}},
			want:   displayIdentity{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registerOnly(t, tt.plugin)
			probes := gatewayProbes(nil)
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
		plugin plugin.Plugin
		want   displayIdentity
	}{
		{
			name:   "declared",
			plugin: plugin.Plugin{Manifest: contracts.Manifest{Kind: "backend-one", DisplayName: "Backend One", Logo: "backend-one", Category: contracts.CategoryBackend}, Declaration: homeDeclaration()},
			want:   displayIdentity{name: "Backend One", logo: "backend-one"},
		},
		{
			name:   "undeclared",
			plugin: plugin.Plugin{Manifest: contracts.Manifest{Kind: "backend-one", Category: contracts.CategoryBackend}, Declaration: homeDeclaration()},
			want:   displayIdentity{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registerOnly(t, tt.plugin)
			suite := suiteWith(t, func(needs *Needs) {
				needs.Accounts = stubAccounts{listed: []Account{{Vendor: "backend-one", Name: "work", Dir: t.TempDir()}, {Vendor: "backend-two", Name: "home"}}}
			})
			for label, check := range vendorAndProfileChecks(t, suite.backendProbes()) {
				if got := (displayIdentity{name: check.DisplayName, logo: check.Logo}); got != tt.want {
					t.Fatalf("%s identity = %+v, want %+v", label, got, tt.want)
				}
			}
		})
	}
}

func TestGatewayCheckCarriesShortNameAndThreadPerAgentFromTheManifest(t *testing.T) {
	registerOnly(t, plugin.Plugin{Manifest: contracts.Manifest{
		Kind:         "gateway-one",
		DisplayName:  "Gateway One",
		ShortName:    "one",
		Logo:         "gateway-one",
		Category:     contracts.CategoryGateway,
		Capabilities: contracts.Capabilities{SessionThreads: true},
	}})
	probes := gatewayProbes(nil)
	if len(probes) != 1 {
		t.Fatalf("probes = %d, want 1", len(probes))
	}
	if got := probes[0].Check; got.ShortName != "one" || !got.ThreadPerAgent {
		t.Fatalf("short name and threads = %q/%t, want one/true", got.ShortName, got.ThreadPerAgent)
	}
}
