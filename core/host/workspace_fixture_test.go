package host

import (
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

func noMCPRegistry() agent.MCPSource {
	return func() ([]agent.MCPServer, error) { return nil, nil }
}
