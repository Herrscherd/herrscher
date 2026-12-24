package connectioncmd

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

const plainKind = "plainkind"

func TestMain(m *testing.M) {
	backendfixture.Declare(&contracts.Default)
	contracts.Default.Register(contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: plainKind, Category: contracts.CategoryBackend},
		Declaration: &contracts.BackendDeclaration{Gateway: contracts.GatewayEnv{BaseURLEnv: "PLAINKIND_BASE_URL"}},
	})
	os.Exit(m.Run())
}
