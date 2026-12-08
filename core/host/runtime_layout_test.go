package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const socketFallbackRoot = "/tmp"

func mkdirSocketFallback(pattern string) (string, error) {
	return os.MkdirTemp(socketFallbackRoot, pattern)
}

func makeShortRoot() (string, error) {
	dir, err := os.MkdirTemp("", "hs-rt-")
	if err != nil {
		return "", err
	}
	if _, fitErr := runtimedir.At(dir); fitErr == nil {
		return dir, nil
	}
	if removeErr := os.Remove(dir); removeErr != nil {
		return "", removeErr
	}
	return mkdirSocketFallback("hs-rt-")
}

func testSocketPath(t *testing.T, name string) string {
	t.Helper()
	root, err := makeShortRoot()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if removeErr := os.RemoveAll(root); removeErr != nil {
			t.Error(removeErr)
		}
	})
	return filepath.Join(root, name)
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

func noMultiplexingLayout() RuntimeLayout {
	return RuntimeLayout{}
}
