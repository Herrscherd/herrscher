package host

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHubDispatchSeedAllowsCoordinatorReentry(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, reg: reg, st: state.NewState(filepath.Join(t.TempDir(), "state.json"))})
	var failures []error
	seed := contracts.Leaf(sessionLeafNames(&failures)(verbSeed), contracts.EffectSend, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("seeded"), h.presence.Reconciling(ctx, func(context.Context) error { return nil })
	}).Bound(oneShotLimit).Reconciled(false)
	if err := reg.MountNative(contracts.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, seed)); err != nil {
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

func mountSessionSeedProbe(t *testing.T, reg *cli.Registry, run func(context.Context, contracts.Input) (contracts.Result, error)) {
	t.Helper()
	var failures []error
	seed := contracts.Leaf(sessionLeafNames(&failures)(verbSeed), contracts.EffectSend, run).Bound(oneShotLimit).Reconciled(false)
	if err := reg.MountNative(contracts.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, seed)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
}

func TestHubDispatchSeedRunsWithItsSeedRuntime(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, reg: reg})
	hadRuntime := false
	mountSessionSeedProbe(t, reg, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		hadRuntime = ctx.Value(oneShotSeedRuntimeKey{}) != nil
		return contracts.DataResult("seeded"), nil
	})
	if _, err := h.Dispatch(WithLocalOperator(context.Background()), []string{"session", "seed"}); err != nil {
		t.Fatal(err)
	}
	if !hadRuntime {
		t.Fatal("session seed ran without its one-shot seed runtime")
	}
}

func TestHubDispatchSeedIsRunHereAndNeverForwardedToTheDaemon(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, reg: reg})
	ran := false
	mountSessionSeedProbe(t, reg, func(context.Context, contracts.Input) (contracts.Result, error) {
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
