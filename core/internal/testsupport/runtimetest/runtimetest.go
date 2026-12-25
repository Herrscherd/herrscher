// Package runtimetest gives a test its own runtime directory, short enough to hold unix sockets.
package runtimetest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const (
	rootPattern  = "hs-rt-"
	fallbackRoot = "/tmp"
)

// Root returns a new private directory that is removed when the test ends.
func Root(tb testing.TB) string {
	tb.Helper()
	root, err := makeRoot()
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() {
		if removeErr := os.RemoveAll(root); removeErr != nil {
			tb.Error(removeErr)
		}
	})
	return root
}

// Layout returns the layout of a new private directory.
func Layout(tb testing.TB) runtimedir.Layout {
	tb.Helper()
	layout, err := runtimedir.At(Root(tb))
	if err != nil {
		tb.Fatal(err)
	}
	return layout
}

// SocketPath returns the path of name in a new private directory.
func SocketPath(tb testing.TB, name string) string {
	tb.Helper()
	return filepath.Join(Root(tb), name)
}

func makeRoot() (string, error) {
	root, err := os.MkdirTemp("", rootPattern)
	if err != nil {
		return "", err
	}
	if _, fitErr := runtimedir.At(root); fitErr == nil {
		return root, nil
	}
	if removeErr := os.Remove(root); removeErr != nil {
		return "", removeErr
	}
	return os.MkdirTemp(fallbackRoot, rootPattern)
}
