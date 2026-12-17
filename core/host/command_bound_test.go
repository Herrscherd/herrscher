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

func TestCommandsJSONExposesDeclaredBounds(t *testing.T) {
	approvalTab := newApprovalTable(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, "", nil, approvalTab, sessionTab)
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

	want := map[string]time.Duration{
		"session shell":    state.MaxApprovalWait + shellTimeout,
		"session move":     moveWaitLimit + moveRunLimit,
		"session pr open":  sessionPRForgeLimit,
		"whoami":           contracts.DefaultBound,
		"approve ask":      state.MaxApprovalWait,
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
