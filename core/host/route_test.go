package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestNativeRouteComesFromTheListedVerbs(t *testing.T) {
	cases := []struct {
		name        string
		path        []string
		daemon      contracts.Daemon
		stateLocked bool
	}{
		{"approve ask is decided by the daemon only", []string{"approve", "ask"}, contracts.DaemonRequired, false},
		{"mcp weight is decided by the daemon only", []string{nsMCP, verbWeight}, contracts.DaemonRequired, false},
		{"session gateways is locked locally", []string{nsSession, "gateways"}, contracts.DaemonIfRunning, true},
		{"session seed runs locally", []string{nsSession, verbSeed}, contracts.DaemonNone, false},
		{"session close is owned by the running daemon", []string{nsSession, "close"}, contracts.DaemonIfRunning, false},
		{"role grant is owned by the running daemon", []string{"role", "grant"}, contracts.DaemonIfRunning, false},
		{"approve list is owned by the running daemon", []string{nsApprove, "list"}, contracts.DaemonIfRunning, false},
		{"memory record stays local", []string{"memory", "record"}, contracts.DaemonNone, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := nativeRoute(tc.path, false)
			if got.daemon != tc.daemon || got.stateLocked != tc.stateLocked {
				t.Fatalf("route = %+v, want daemon %v stateLocked %t", got, tc.daemon, tc.stateLocked)
			}
		})
	}
}
