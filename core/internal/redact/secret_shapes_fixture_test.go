package redact

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func registerSecretShapes(t *testing.T, prefixes ...string) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	shapes := make([]plugin.SecretShape, 0, len(prefixes))
	for _, prefix := range prefixes {
		shapes = append(shapes, plugin.SecretShape{Prefix: prefix})
	}
	plugin.Register(plugin.Plugin{SecretShapes: shapes})
}
