package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func mcpRouteRegistry(t *testing.T, weigh cli.Runner) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	listed := func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("listed"), nil
	}
	if err := mountMCPFamily(reg, mcpRegistry{}, weigh, listed); err != nil {
		t.Fatalf("mountMCPFamily: %v", err)
	}
	return reg
}

func weighedRunner(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.DataResult("weighed"), nil
}

func TestMCPWeightDoesNotWaitForTheDispatchLock(t *testing.T) {
	reg := mcpRouteRegistry(t, weighedRunner)
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: reg})

	h.dispatchMu.Lock()
	defer h.dispatchMu.Unlock()
	done := make(chan struct{})
	var out string
	var err error
	go func() {
		out, err = cli.Plain(h.Dispatch(WithLocalOperator(context.Background()), []string{nsMCP, verbWeight, "--agent", "arc"}))
		close(done)
	}()

	select {
	case <-done:
		if err != nil || out != "weighed" {
			t.Fatalf("Dispatch = (%q, %v), want weighed/nil", out, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mcp weight waited for dispatchMu: a report that changes nothing must not hold up the other commands")
	}
}

func TestEveryOtherMCPLeafWaitsForTheDispatchLock(t *testing.T) {
	reg := mcpRouteRegistry(t, weighedRunner)
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: state.NewState(filepath.Join(t.TempDir(), "state.json")), reg: reg, live: make(map[string]liveSession)})

	h.dispatchMu.Lock()
	done := make(chan error, 1)
	go func() {
		_, err := h.Dispatch(WithLocalOperator(context.Background()), []string{nsMCP, verbMCPHeader, "--session", "lead", "--name", "docs"})
		done <- err
	}()
	select {
	case err := <-done:
		h.dispatchMu.Unlock()
		t.Fatalf("mcp header ran while dispatchMu was held (err %v): only mcp weight skips the reconciliation", err)
	case <-time.After(200 * time.Millisecond):
	}
	h.dispatchMu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("mcp header after the lock was released: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mcp header never ran once dispatchMu was released")
	}
}

func TestMCPWeightRefusesWithoutADaemon(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "without deep", args: []string{nsMCP, verbWeight, "--agent", "arc"}},
		{name: "with deep", args: []string{nsMCP, verbWeight, "--agent", "arc", "--deep"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := mcpRouteRegistry(t, mcpWeightRun(clitext.NewMessages(), func() i18n.Language { return i18n.English }, nil, mcpweight.NewMeasurer(), nil, testKeeper(t)))
			noDaemon := func(context.Context, string, []string) (string, bool, error) { return "", false, nil }
			forwardDaemonOwnedCommands(reg, RuntimeLayout{}, "inst", noDaemon, false)

			_, err := reg.Dispatch(context.Background(), tc.args)
			if !errors.Is(err, errDaemonRequired) {
				t.Fatalf("err = %v, want the daemon-required refusal", err)
			}
		})
	}
}

func TestMCPWeightIsAnsweredByTheDaemonWhenOneListens(t *testing.T) {
	reg := mcpRouteRegistry(t, mcpWeightRun(clitext.NewMessages(), func() i18n.Language { return i18n.English }, nil, mcpweight.NewMeasurer(), nil, testKeeper(t)))
	var forwarded []string
	daemon := func(_ context.Context, _ string, argv []string) (string, bool, error) {
		forwarded = argv
		return "[]", true, nil
	}
	forwardDaemonOwnedCommands(reg, RuntimeLayout{}, "inst", daemon, false)

	out, err := cli.Plain(reg.Dispatch(context.Background(), []string{nsMCP, verbWeight, "--agent", "arc", "--deep"}))
	if err != nil || out != "[]" {
		t.Fatalf("Dispatch = (%q, %v), want the daemon's answer", out, err)
	}
	if len(forwarded) < 2 || forwarded[0] != nsMCP || forwarded[1] != verbWeight {
		t.Fatalf("forwarded argv = %v, want the mcp weight command", forwarded)
	}
}
