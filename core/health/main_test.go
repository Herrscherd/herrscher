package health_test

import (
	"context"
	"errors"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var errTestForgeUnused = errors.New("test forge is not dialled")

func TestMain(m *testing.M) {
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "testforge", Category: contracts.CategoryForge},
		Forge: func(context.Context, contracts.PluginConfig, contracts.ForgeHost, contracts.ForgeCredentials) (contracts.Forge, error) {
			return nil, errTestForgeUnused
		},
	})
	os.Exit(m.Run())
}
