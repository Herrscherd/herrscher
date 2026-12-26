package modelcmd

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestADisabledBackendIsNotOffered(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: "cedar", Category: contracts.CategoryBackend}})
	contracts.Default.Register(contracts.Plugin{Manifest: contracts.Manifest{Kind: "banyan", Category: contracts.CategoryBackend}})

	needs := Needs{BackendEnabled: func(vendor string) bool { return vendor != "cedar" }}
	offered := needs.enabledBackends()
	if len(offered) != 1 || offered[0].Manifest.Kind != "banyan" {
		t.Fatalf("enabled backends = %v, want only banyan", offered)
	}
}
