//go:build windows

package daemonlink_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func TestTheSocketsAreNamedPipes(t *testing.T) {
	for got, want := range map[string]string{
		daemonlink.CommandPath(runtimedir.Layout{}, "instance-1"): `\\.\pipe\herrscher-command-instance-1`,
		daemonlink.EventsPath(runtimedir.Layout{}, "instance-1"):  `\\.\pipe\herrscher-events-instance-1`,
	} {
		if got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
	}
}
