package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
)

var errTestBackendNotStarted = errors.New("test backend is not started")

func testBackendPlugin(kind string) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: kind}}},
		Backend: func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
			return nil, errTestBackendNotStarted
		},
		Declaration: &backend.Declaration{
			Home: backend.HomeDeclaration{Env: strings.ToUpper(kind) + "_HOME", Dir: "." + kind},
		},
	}
}

func registerBackendKinds(t *testing.T, kinds ...string) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for _, kind := range kinds {
		if kind == backendfixture.Kind {
			backendfixture.Declare(&plugin.Default)
			continue
		}
		plugin.Default.Register(testBackendPlugin(kind))
	}
}
