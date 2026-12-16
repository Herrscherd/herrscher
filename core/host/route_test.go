package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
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
		{"host add is owned by the running daemon", []string{"host", "add"}, contracts.DaemonIfRunning, false},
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

func TestMountedLeafRouteIsReadFromItsNode(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	probe, err := contracts.ParseName("probe")
	if err != nil {
		t.Fatal(err)
	}
	write, err := contracts.ParseName("write")
	if err != nil {
		t.Fatal(err)
	}
	read, err := contracts.ParseName("read")
	if err != nil {
		t.Fatal(err)
	}
	noop := func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	family := contracts.Family(
		probe, contracts.RoleOperator,
		contracts.Leaf(write, contracts.EffectWrite, noop),
		contracts.Leaf(read, contracts.EffectRead, noop),
	).Daemon(contracts.DaemonRequired).StateLocked(true)
	if err := reg.Mount(contracts.Native(), family); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	index := reg.Index()

	written := commandRouteOf(index, contracts.Cmd{Path: []string{"probe", "write"}})
	if written.daemon != contracts.DaemonRequired || !written.stateLocked || !written.writes {
		t.Fatalf("mounted write route = %+v, want daemon required, state locked and writes", written)
	}
	reading := commandRouteOf(index, contracts.Cmd{Path: []string{"probe", "read"}, ReadOnly: true})
	if reading.writes {
		t.Fatalf("mounted read route = %+v, want no write", reading)
	}
}
