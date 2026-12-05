package host

import (
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const shortRootPreferred = "/tmp"

func shortRootBase(isDirectory func(string) bool, fallback string) string {
	if isDirectory(shortRootPreferred) {
		return shortRootPreferred
	}
	return fallback
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func makeShortRoot() (string, error) {
	return os.MkdirTemp(shortRootBase(isDirectory, os.TempDir()), "hs-rt-")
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
