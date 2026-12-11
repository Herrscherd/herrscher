package config

import (
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestMain(m *testing.M) {
	backendfixture.DeclarePool(&contracts.Default, "arbor", contracts.UpstreamDeclaration{BaseURL: "https://api.arbor.example"})
	backendfixture.DeclarePool(&contracts.Default, "orchard", contracts.UpstreamDeclaration{BaseURL: "https://api.orchard.example"})
	backendfixture.DeclarePool(&contracts.Default, "yew", contracts.UpstreamDeclaration{BaseURL: "https://api.yew.example"})
	os.Exit(m.Run())
}
