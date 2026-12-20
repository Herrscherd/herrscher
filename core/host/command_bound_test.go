package host

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func declaredBounds(t *testing.T) map[string]*int64 {
	t.Helper()
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	out, err := cli.Plain(reg.Dispatch(ctx, []string{"commands", "--json"}))
	if err != nil {
		t.Fatalf("commands --json: %v", err)
	}
	var specs []struct {
		Path         []string `json:"path"`
		BoundSeconds *int64   `json:"bound_seconds"`
	}
	if err := json.Unmarshal([]byte(out), &specs); err != nil {
		t.Fatalf("commands --json did not answer JSON: %v", err)
	}
	bounds := make(map[string]*int64, len(specs))
	for _, s := range specs {
		bounds[strings.Join(s.Path, " ")] = s.BoundSeconds
	}
	return bounds
}

func TestCommandsJSONExposesDeclaredBounds(t *testing.T) {
	bounds := declaredBounds(t)

	want := map[string]time.Duration{
		"session shell":    state.MaxApprovalWait + shellTimeout,
		"session move":     moveWaitLimit + moveRunLimit,
		"session pr open":  sessionPRForgeLimit,
		"host check":       hostCheckLimit,
		"whoami":           contracts.DefaultBound,
		"approve ask":      hookDeskBound(),
		"host provision":   manager.ServiceBuildTimeout + 5*time.Minute,
		"usage":            maxLimitsTimeout,
		"session create":   manager.HostRoomWait + manager.CloneTimeout + 5*time.Second,
		"session resume":   manager.HostRoomWait + 5*time.Second,
		"session commit":   sessionGitLimit,
		"session rewind":   sessionGitLimit,
		"session merge":    sessionMergeLimit,
		"session delegate": sessionSpawnLimit,
		"session fanout":   sessionSpawnLimit,
		"session fork":     sessionSpawnLimit,
		"models refresh":   modelsRefreshLimit,
		"mcp restart":      mcpRestartLimit,
		"session seed":     seedLimit,
	}
	for path, d := range want {
		got := bounds[path]
		if got == nil {
			t.Errorf("commands --json omits bound_seconds for %q", path)
			continue
		}
		if *got != int64(d/time.Second) {
			t.Errorf("bound_seconds of %q = %d, want %d", path, *got, int64(d/time.Second))
		}
	}
	if _, ok := bounds["session shell"]; !ok {
		t.Fatal("session shell missing from commands --json")
	}
}

func TestDeclaredBoundsAreTheSumOfTheirNamedTerms(t *testing.T) {
	bounds := declaredBounds(t)
	spawn := []time.Duration{manager.HostRoomWait, manager.CloneTimeout}
	rounds := defaultCheckRounds()
	terms := map[string][]time.Duration{
		"host check":       {rounds.version, rounds.reach, rounds.probe},
		"host add":         {contracts.DefaultBound, manager.ServiceBuildTimeout, 5 * time.Minute},
		"session shell":    {state.MaxApprovalWait, shellTimeout},
		"session move":     {moveWaitLimit, moveRunLimit},
		"session create":   {manager.HostRoomWait, manager.CloneTimeout, 5 * time.Second},
		"session resume":   {manager.HostRoomWait, 5 * time.Second},
		"host provision":   {manager.ServiceBuildTimeout, 5 * time.Minute},
		"session merge":    {sessionGitLimit, sessionGitLimit},
		"session delegate": spawn,
		"session fanout":   spawn,
		"session fork":     spawn,
		"session seed":     {seedMaxTurnTimeout, seedConsolidateTimeout, 2 * seedJoinGrace, persistWriteGrace},
		"mcp restart":      {mcpSignInWait, manager.MCPOperationTimeout},
		"approve mode":     {manager.MCPOperationTimeout, manager.MCPRefreshMargin},
		"approve ask":      {state.MaxApprovalWait, state.DeskAnswerMargin},
	}
	for path, parts := range terms {
		var sum time.Duration
		for _, d := range parts {
			sum += d
		}
		got := bounds[path]
		if got == nil {
			t.Errorf("commands --json omits bound_seconds for %q", path)
			continue
		}
		if *got != int64(sum/time.Second) {
			t.Errorf("bound_seconds of %q = %ds, want the sum of its terms %ds", path, *got, int64(sum/time.Second))
		}
	}
}
