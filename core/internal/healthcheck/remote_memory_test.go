package healthcheck

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
)

func TestInRemoteModeTheServingMemoryIsAskedAndNoLocalOneIs(t *testing.T) {
	cases := map[string]struct {
		answer health.RemoteMemory
		want   contracts.HealthState
	}{
		"served":  {health.RemoteMemory{Instance: "memory-far", Addr: "127.0.0.1:7000"}, contracts.HealthOK},
		"refused": {health.RemoteMemory{Reason: &health.Reason{Key: clitext.RemoteRivalMemories}}, contracts.HealthDown},
		"new sessions refused": {
			health.RemoteMemory{Instance: "memory-far", Addr: "127.0.0.1:7000", Reason: &health.Reason{Key: clitext.RemoteRivalMemories}},
			contracts.HealthDegraded,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			registerOnly(t, plugin.Plugin{
				Manifest: contracts.Manifest{Kind: "vault", Category: contracts.CategoryMemory},
				Memory: func(context.Context, contracts.PluginConfig) (memory.Memory, error) {
					return nil, errors.New("the local memory was opened in remote mode")
				},
				Probe: func(context.Context, contracts.ProbeAccess) contracts.ProbeReport {
					t.Error("the local memory was probed in remote mode")
					return contracts.ProbeReport{State: contracts.HealthOK}
				},
			})
			snapshot := suiteWith(t, func(needs *Needs) {
				needs.RemoteMemory = func(context.Context) health.RemoteMemory { return tc.answer }
			}).Run(t.Context(), Request{})
			if local := checkNamed(t, snapshot, health.GroupMemory, "vault"); local.Report.State != contracts.HealthOff {
				t.Errorf("local memory = %v, want off: the daemon does not use it", local.Report.State)
			}
			remote := checkNamed(t, snapshot, health.GroupMemory, health.ServiceRemoteMemory)
			if remote.Report.State != tc.want || remote.Facts.RemoteMemory == nil || *remote.Facts.RemoteMemory != tc.answer {
				t.Errorf("remote memory = %v with %+v, want %v with %+v", remote.Report.State, remote.Facts.RemoteMemory, tc.want, tc.answer)
			}
		})
	}
}

func TestAMemorySilentToTheEndOfItsTimeStillTellsItsReason(t *testing.T) {
	const timeToTell = 100 * time.Millisecond
	registerOnly(t)
	synctest.Test(t, func(t *testing.T) {
		probes := memoryProbes(func(ctx context.Context) health.RemoteMemory {
			<-ctx.Done()
			time.Sleep(timeToTell)
			return health.RemoteMemory{Reason: &health.Reason{Key: clitext.RemoteWaiting}}
		})
		checks, _ := health.Runner{}.Run(t.Context(), probes, false)
		if len(checks) != 1 || checks[0].Facts.RemoteMemory == nil || checks[0].Facts.RemoteMemory.Reason.Key != clitext.RemoteWaiting {
			t.Fatalf("checks = %+v, want the reason of the silent memory before the time runs out", checks)
		}
	})
}
