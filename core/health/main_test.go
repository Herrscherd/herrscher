package health_test

import (
	"context"
	"errors"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

var errTestForgeUnused = errors.New("test forge is not dialled")

func TestMain(m *testing.M) {
	plugin.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "testforge", Category: contracts.CategoryForge},
		Forge: func(context.Context, contracts.PluginConfig, contracts.ForgeHost, forge.Credentials) (forge.Forge, error) {
			return nil, errTestForgeUnused
		},
	})
	os.Exit(m.Run())
}
