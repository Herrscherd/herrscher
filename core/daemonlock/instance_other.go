//go:build !unix && !windows

package daemonlock

import "github.com/Herrscherd/herrscher/core/internal/runtimedir"

// Instance claims nothing on this platform, which has no lock to offer.
func Instance(runtimedir.Layout, string) (func(), error) {
	return func() {}, nil
}
