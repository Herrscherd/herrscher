package manage

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/host"
)

const gatewaysCatalog = `[
  {"module": "example.test/acme/chat", "category": "gateway", "kind": "chat", "display": "Chat", "order": 2},
  {"module": "example.test/acme/relay", "category": "gateway", "kind": "relay", "display": "Relay", "order": 1},
  {"module": "example.test/acme/engine", "category": "backend", "kind": "engine", "display": "Engine"}
]`

func TestTheInstallableGatewaysAreThoseTheBuildLacks(t *testing.T) {
	compiled := plugin.Plugin{Setup: &plugin.SetupDeclaration{Module: "example.test/acme/chat"}}
	compiled.Manifest.Category = catGateway
	compiled.Manifest.Kind = "chat"
	relay := host.InstallableGateway{Name: "relay", Module: "example.test/acme/relay", DisplayName: "Relay"}
	chat := host.InstallableGateway{Name: "chat", Module: "example.test/acme/chat", DisplayName: "Chat"}
	cases := []struct {
		name    string
		plugins []plugin.Plugin
		want    []host.InstallableGateway
	}{
		{name: "a build without gateways", want: []host.InstallableGateway{relay, chat}},
		{name: "a build that holds one of them", plugins: []plugin.Plugin{compiled}, want: []host.InstallableGateway{relay}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			modules, err := joinModules(tc.plugins, []byte(gatewaysCatalog))
			if err != nil {
				t.Fatal(err)
			}
			if got := modules.installableGateways(); !slices.Equal(got, tc.want) {
				t.Fatalf("installable gateways = %+v, want %+v", got, tc.want)
			}
		})
	}
}
