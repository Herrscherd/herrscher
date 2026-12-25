package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func testSocketPath(t *testing.T, name string) string {
	t.Helper()
	return runtimetest.SocketPath(t, name)
}

func isolatedRuntimeDir(t *testing.T) runtimedir.Layout {
	t.Helper()
	return runtimetest.Layout(t)
}

func testRuntime(t *testing.T) RuntimeLayout {
	t.Helper()
	return runtimetest.Layout(t)
}

func noMultiplexingLayout() RuntimeLayout {
	return RuntimeLayout{}
}
