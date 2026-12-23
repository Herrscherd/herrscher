package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestHubDispatchSeedAllowsCoordinatorReentry(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: reg})
	var failures []error
	seed := contracts.Leaf(sessionLeafNames(&failures)(verbSeed), contracts.EffectSend, func(context.Context, contracts.Input) (contracts.Result, error) {
		h.dispatchMu.Lock()
		defer h.dispatchMu.Unlock()
		return contracts.DataResult("seeded"), nil
	}).Bound(seedLimit).Reconciled(false)
	if err := mountNative(reg, contracts.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, seed)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}

	done := make(chan struct{})
	var out string
	var err error
	go func() {
		out, err = cli.Plain(h.Dispatch(WithLocalOperator(context.Background()), []string{"session", "seed"}))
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
