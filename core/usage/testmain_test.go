package usage

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestMain(m *testing.M) {
	declareVendor("pine", "yew", contracts.UsageDeclaration{Name: "Pine", Glyph: "♣", Tone: 0xe6e6e6, Order: 3})
	declareVendor("acacia", "", contracts.UsageDeclaration{Name: "Acacia", Glyph: "▲", Tone: 0xb48cff, Order: 2})
	declareVendor("cedar", "orchard", contracts.UsageDeclaration{Name: "Cedar", Glyph: "◎", Tone: 0x8fb4ff, Order: 1})
	declareVendor("banyan", "arbor", contracts.UsageDeclaration{Name: "Banyan", Glyph: "✳", Tone: 0xe08a6a, Unpriced: []string{"opus"}})
	os.Exit(m.Run())
}

func declareVendor(kind, provider string, usage contracts.UsageDeclaration) {
	declaration := &contracts.BackendDeclaration{Usage: usage, Gateway: contracts.GatewayEnv{Provider: provider}}
	if provider != "" {
		declaration.Upstream.BaseURL = "https://" + provider + ".example"
	}
	contracts.Default.Register(contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Declaration: declaration,
	})
}
