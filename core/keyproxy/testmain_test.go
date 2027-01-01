package keyproxy

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

const testPool = "arbor"

func TestMain(m *testing.M) {
	backendfixture.DeclarePool(&plugin.Default, testPool, backend.UpstreamDeclaration{BaseURL: "https://api.arbor.example"})
	os.Exit(m.Run())
}
