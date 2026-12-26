package host

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func declareWorkspaceBackend(t *testing.T) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	backendfixture.DeclareVendors(&contracts.Default)
}

func readHostFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func noMCPRegistry() agent.MCPSource {
	return func() ([]agent.MCPServer, error) { return nil, nil }
}
