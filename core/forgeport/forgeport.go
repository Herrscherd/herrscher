// Package forgeport opens the registered forge plugins through the contracts port, never a command line.
package forgeport

import (
	"context"
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ErrNoPlugin matches the error Open returns when no forge plugin of the requested kind is built.
var ErrNoPlugin = errors.New("no forge plugin of this kind is built in")

// Open builds the live forge of kind for host with creds, matching [ErrNoPlugin] when none of that kind is registered.
func Open(ctx context.Context, kind string, host contracts.ForgeHost, creds contracts.ForgeCredentials) (contracts.Forge, error) {
	plugins := contracts.Default.Forges()
	for index := range plugins {
		if plugins[index].Manifest.Kind == kind && plugins[index].Forge != nil {
			return plugins[index].Forge(ctx, contracts.PluginConfig{}, host, creds)
		}
	}
	return nil, fmt.Errorf("%w: %q", ErrNoPlugin, kind)
}

func soleForge() (contracts.Plugin, bool) {
	plugins := contracts.Default.Forges()
	if len(plugins) != 1 {
		return contracts.Plugin{}, false
	}
	return plugins[0], true
}
