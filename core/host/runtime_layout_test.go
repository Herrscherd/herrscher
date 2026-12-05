package host

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const shortRootBase = "/tmp"

func makeShortRoot() (string, error) {
	base := os.TempDir()
	if info, err := os.Stat(shortRootBase); err == nil && info.IsDir() {
		base = shortRootBase
	}
	return os.MkdirTemp(base, "hs-rt-")
}

func isolatedRuntimeDir(t *testing.T) runtimedir.Layout {
	t.Helper()
	dir, err := makeShortRoot()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			t.Error(removeErr)
		}
	})
	layout, err := runtimedir.At(dir)
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

func testRuntime(t *testing.T) RuntimeLayout {
	t.Helper()
	return isolatedRuntimeDir(t)
}
