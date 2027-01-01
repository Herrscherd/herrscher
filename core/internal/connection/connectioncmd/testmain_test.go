package connectioncmd

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

const plainKind = "plainkind"

func TestMain(m *testing.M) {
	backendfixture.Declare(&plugin.Default)
	plugin.Default.Register(plugin.Plugin{
		Manifest:    contracts.Manifest{Kind: plainKind, Category: contracts.CategoryBackend},
		Declaration: &backend.Declaration{Gateway: backend.GatewayEnv{BaseURLEnv: "PLAINKIND_BASE_URL"}},
	})
	os.Exit(m.Run())
}
