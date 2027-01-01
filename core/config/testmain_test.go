package config

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestMain(m *testing.M) {
	backendfixture.DeclarePool(&plugin.Default, "arbor", backend.UpstreamDeclaration{BaseURL: "https://api.arbor.example"})
	backendfixture.DeclarePool(&plugin.Default, "orchard", backend.UpstreamDeclaration{BaseURL: "https://api.orchard.example"})
	backendfixture.DeclarePool(&plugin.Default, "yew", backend.UpstreamDeclaration{BaseURL: "https://api.yew.example"})
	os.Exit(m.Run())
}
