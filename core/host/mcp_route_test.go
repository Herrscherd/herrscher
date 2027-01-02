package host

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state/mcpview"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func mcpCommandsOver(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	messages := clitext.NewMessages()
	reg := cli.NewRegistry(messages)
	agents := mcpAgents{agents: singleAgent{name: "arc"}}
	sessions := mcpSessions{Sessions: mcpview.Sessions{Store: st}, table: newSessionTable(tableNeeds{messages: messages})}
	if err := mountMCPFamily(reg, messages, testLanguage(), newMCPRegistry(agents, sessions, testKeeper(t), mcpweight.NewMeasurer(), func() bool { return false }), provision.New(provision.Needs{}), mcpUsage{store: st, log: slog.Default()}); err != nil {
		t.Fatalf("mountMCPFamily: %v", err)
	}
	return reg
}

func mcpRouteRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	return mcpCommandsOver(t, state.NewState(filepath.Join(t.TempDir(), "state.json")))
}

func mcpRouteHub(t *testing.T) *hub {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	return testHub(t, hubNeeds{store: st, reg: mcpCommandsOver(t, st)})
}

func TestMCPWeightDoesNotWaitForTheDispatchLock(t *testing.T) {
	h := mcpRouteHub(t)

	holdDispatch(t, h)
	done := make(chan struct{})
	var out string
	var err error
	go func() {
		out, err = dispatchText(WithLocalOperator(context.Background()), h, []string{mcpcmd.FamilyName, "weight", "--agent", "arc", "--json"})
		close(done)
	}()

	select {
	case <-done:
		if err != nil || out != "[]" {
			t.Fatalf("Dispatch = (%q, %v), want an empty report", out, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mcp weight waited for the dispatch lock: a report that changes nothing must not hold up the other commands")
	}
}

func TestEveryOtherMCPLeafWaitsForTheDispatchLock(t *testing.T) {
	h := mcpRouteHub(t)

	release := holdDispatch(t, h)
	done := make(chan error, 1)
	go func() {
		_, err := h.Dispatch(WithLocalOperator(context.Background()), []string{mcpcmd.FamilyName, "list"})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("mcp list ran while the dispatch lock was held (err %v): only mcp weight skips the reconciliation", err)
	case <-time.After(200 * time.Millisecond):
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("mcp list after the lock was released: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("mcp list never ran once dispatchMu was released")
	}
}

func TestMCPWeightRefusesWithoutADaemon(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{name: "without deep", args: []string{mcpcmd.FamilyName, "weight", "--agent", "arc"}},
		{name: "with deep", args: []string{mcpcmd.FamilyName, "weight", "--agent", "arc", "--deep"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := mcpRouteRegistry(t)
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
	reg := mcpRouteRegistry(t)
	var forwarded []string
	daemon := func(_ context.Context, _ string, argv []string) (string, bool, error) {
		forwarded = argv
		return "[]", true, nil
	}
	forwardDaemonOwnedCommands(reg, RuntimeLayout{}, "inst", daemon, false)

	out, err := dispatchText(context.Background(), reg, []string{mcpcmd.FamilyName, "weight", "--agent", "arc", "--deep"})
	if err != nil || out != "[]" {
		t.Fatalf("Dispatch = (%q, %v), want the daemon's answer", out, err)
	}
	if len(forwarded) < 2 || forwarded[0] != mcpcmd.FamilyName || forwarded[1] != "weight" {
		t.Fatalf("forwarded argv = %v, want the mcp weight command", forwarded)
	}
}
