package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
)

func TestTheRouteOfEachVerbComesFromItsLeaf(t *testing.T) {
	reg := productionRegistry(t)
	cases := []struct {
		name   string
		path   []string
		daemon contracts.Daemon
	}{
		{"mcp weight is decided by the daemon only", []string{mcpcmd.FamilyName, "weight"}, contracts.DaemonRequired},
		{"session seed runs locally", []string{nsSession, verbSeed}, contracts.DaemonNone},
		{"session close is owned by the running daemon", []string{nsSession, "close"}, contracts.DaemonIfRunning},
		{"role grant is owned by the running daemon", []string{"role", "grant"}, contracts.DaemonIfRunning},
		{"approve list is owned by the running daemon", []string{nsApprove, "list"}, contracts.DaemonIfRunning},
		{"memory record is handed to the running daemon", []string{"memory", "record"}, contracts.DaemonIfRunning},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mountedRoute(t, reg, tc.path); got.daemon != tc.daemon {
				t.Fatalf("route = %+v, want daemon %v", got, tc.daemon)
			}
		})
	}
}
