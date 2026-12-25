//go:build unix

package daemonlock

import "github.com/Herrscherd/herrscher/core/internal/runtimedir"

// Instance claims the right to serve one instance of this user, whatever its state file, and returns the release. An InstanceHeldError reports another daemon that serves it.
func Instance(layout runtimedir.Layout, instanceID string) (func(), error) {
	path := layout.Lock(instanceID)
	if err := layout.Check(path); err != nil {
		return nil, err
	}
	lock, err := take(path)
	if err != nil {
		return nil, err
	}
	if lock.release == nil {
		return nil, &InstanceHeldError{Lock: path}
	}
	return lock.release, nil
}
