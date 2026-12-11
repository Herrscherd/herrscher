package keyproxy

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

const testPool = "arbor"

func TestMain(m *testing.M) {
	backendfixture.DeclarePool(&contracts.Default, testPool, contracts.UpstreamDeclaration{BaseURL: "https://api.arbor.example"})
	os.Exit(m.Run())
}
