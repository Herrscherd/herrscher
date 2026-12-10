package redact

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func registerSecretShapes(t *testing.T, prefixes ...string) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	shapes := make([]contracts.SecretShape, 0, len(prefixes))
	for _, prefix := range prefixes {
		shapes = append(shapes, contracts.SecretShape{Prefix: prefix})
	}
	contracts.Register(contracts.Plugin{SecretShapes: shapes})
}
