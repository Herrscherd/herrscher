package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var errTestBackendNotStarted = errors.New("test backend is not started")

func testBackendPlugin(kind string) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: kind}}},
		Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			return nil, errTestBackendNotStarted
		},
		Declaration: &contracts.BackendDeclaration{
			Home: contracts.HomeDeclaration{Env: strings.ToUpper(kind) + "_HOME", Dir: "." + kind},
		},
	}
}

func registerBackendKinds(t *testing.T, kinds ...string) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	for _, kind := range kinds {
		if kind == backendfixture.Kind {
			backendfixture.Declare(&contracts.Default)
			continue
		}
		contracts.Default.Register(testBackendPlugin(kind))
	}
}
