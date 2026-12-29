package host

import (
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/envx"
)

// CaptureGatewayConfig hides the gateway configuration keys of plugins from the environment and returns the function that restores them.
func CaptureGatewayConfig(plugins []plugin.Plugin) func() {
	return envx.Hide(gatewayConfigKeys(plugins))
}

func gatewayConfigKeys(plugins []plugin.Plugin) []string {
	var keys []string
	for idx := range plugins {
		declared := plugins[idx]
		if declared.Gateway == nil {
			continue
		}
		for index := range declared.Manifest.Config {
			if env := declared.Manifest.Config[index].Env; env != "" {
				keys = append(keys, env)
			}
		}
	}
	return keys
}
