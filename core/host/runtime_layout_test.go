package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const socketFallbackRoot = "/tmp"

func makeShortRoot() (string, error) {
	dir, err := os.MkdirTemp("", "hs-rt-")
	if err != nil {
		return "", err
	}
	if _, fitErr := runtimedir.At(dir); fitErr == nil {
		return dir, nil
	}
	if err = os.Remove(dir); err != nil {
		return "", err
	}
	return os.MkdirTemp(socketFallbackRoot, "hs-rt-")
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
