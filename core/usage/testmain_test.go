package usage

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestMain(m *testing.M) {
	declareVendor("pine", "yew", backend.UsageDeclaration{Name: "Pine", Glyph: "♣", Tone: 0xe6e6e6, Order: 3})
	declareVendor("acacia", "", backend.UsageDeclaration{Name: "Acacia", Glyph: "▲", Tone: 0xb48cff, Order: 2})
	declareVendor("cedar", "orchard", backend.UsageDeclaration{Name: "Cedar", Glyph: "◎", Tone: 0x8fb4ff, Order: 1})
	declareVendor("banyan", "arbor", backend.UsageDeclaration{Name: "Banyan", Glyph: "✳", Tone: 0xe08a6a, Unpriced: []string{"opal"}})
	os.Exit(m.Run())
}

func declareVendor(kind, provider string, usage backend.UsageDeclaration) {
	declaration := &backend.Declaration{Usage: usage, Gateway: backend.GatewayEnv{Provider: provider}}
	if provider != "" {
		declaration.Upstream.BaseURL = "https://" + provider + ".example"
	}
	plugin.Default.Register(plugin.Plugin{
		Manifest:    contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Declaration: declaration,
	})
}
