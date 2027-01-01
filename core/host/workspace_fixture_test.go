package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func declareWorkspaceBackend(t *testing.T) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	backendfixture.Declare(&plugin.Default)
	backendfixture.DeclareVendors(&plugin.Default)
}
