package host

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func TestHubDispatchSeedAllowsCoordinatorReentry(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, hubNeeds{reg: reg, store: state.NewState(filepath.Join(t.TempDir(), "state.json"))})
	var failures []error
	seed := command.Leaf(sessionLeafNames(&failures)(verbSeed), contracts.EffectSend, func(ctx context.Context, _ command.Input) (contracts.Result, error) {
		return contracts.DataResult("seeded"), h.presence.Reconciling(ctx, func(context.Context) error { return nil })
	}).Bound(oneShotLimit).Reconciled(false)
	if err := reg.MountNative(command.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, seed)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}

	done := make(chan struct{})
	var out string
	var err error
	go func() {
		out, err = dispatchText(WithLocalOperator(context.Background()), h, []string{"session", "seed"})
		close(done)
	}()

	select {
	case <-done:
		if err != nil || out != "seeded" {
			t.Fatalf("Dispatch = (%q, %v), want seeded/nil", out, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("session seed held dispatchMu across coordinator re-entry")
	}
}

func mountSessionSeedProbe(t *testing.T, reg *cli.Registry, run func(context.Context, command.Input) (contracts.Result, error)) {
	t.Helper()
	var failures []error
	seed := command.Leaf(sessionLeafNames(&failures)(verbSeed), contracts.EffectSend, run).Bound(oneShotLimit).Reconciled(false)
	if err := reg.MountNative(command.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, seed)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
}

func TestTheHubServesItselfItsPresenceAndItsSeeds(t *testing.T) {
	h := testHub(t, hubNeeds{})
	live := h.serving(nil, nil, nil)
	if live.launcher != sessionstore.Launcher(h) {
		t.Errorf("sessions are launched by %v, want the hub", live.launcher)
	}
	if live.bridges != bridgeRestarter(h.presence) {
		t.Errorf("bridges are restarted by %v, want the hub's presence", live.bridges)
	}
	seeded := oneShotDesk{sessions: idleTable(), served: live.seeds}.runtime()
	t.Cleanup(seeded.persists.Begin())
	if pending := h.sessions.persists.Pending(); pending != 1 {
		t.Errorf("the daemon tracks %d writes of a one-shot, want 1", pending)
	}
}

func TestHubDispatchSeedIsRunHereAndNeverForwardedToTheDaemon(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, hubNeeds{reg: reg})
	ran := false
	mountSessionSeedProbe(t, reg, func(context.Context, command.Input) (contracts.Result, error) {
		ran = true
		return contracts.DataResult("seeded"), nil
	})
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		t.Error("session seed was forwarded to the daemon")
		return "", true, nil
	}, false)
	if _, err := h.Dispatch(WithLocalOperator(context.Background()), []string{"session", "seed"}); err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("session seed did not run here")
	}
}
