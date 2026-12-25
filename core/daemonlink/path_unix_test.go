//go:build !windows

package daemonlink_test

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func TestTheSocketsAreAtTheirDocumentedLocation(t *testing.T) {
	layout := runtimetest.Layout(t)
	for got, name := range map[string]string{
		daemonlink.CommandPath(layout, "instance-1"): "herrscher-command-instance-1.sock",
		daemonlink.EventsPath(layout, "instance-1"):  "herrscher-events-instance-1.sock",
	} {
		if want := filepath.Join(layout.Dir(), name); got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
	}
}
