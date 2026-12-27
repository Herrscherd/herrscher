package host

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/oneshot"
	"github.com/Herrscherd/herrscher/core/internal/session/shell"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/usage"
)

func declaredBounds(t *testing.T) map[string]*int64 {
	t.Helper()
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}

	out, err := dispatchText(ctx, reg, []string{"commands", "--json"})
	if err != nil {
		t.Fatalf("commands --json: %v", err)
	}
	var specs []struct {
		Path  []string `json:"path"`
		Bound *int64   `json:"bound"`
	}
	if err := json.Unmarshal([]byte(out), &specs); err != nil {
		t.Fatalf("commands --json did not answer JSON: %v", err)
	}
	bounds := make(map[string]*int64, len(specs))
	for _, s := range specs {
		bounds[strings.Join(s.Path, " ")] = s.Bound
	}
	return bounds
}

func TestCommandsJSONExposesDeclaredBounds(t *testing.T) {
	bounds := declaredBounds(t)

	want := map[string]time.Duration{
		"session shell":    approval.MaxWait + shell.Timeout,
		"session move":     relocation.WaitLimit + relocation.RunLimit,
		"session pr open":  forgeLimit,
		"host check":       fleet.CheckLimit,
		"host accounts":    fleet.AccountsLimit,
		"whoami":           contracts.DefaultBound,
		"approve ask":      consent.HookBound,
		"host provision":   service.BuildTimeout + 5*time.Minute,
		"usage":            usage.MaxLimitsTimeout,
		"session create":   lifecycle.RoomWait + workplace.CloneTimeout + 5*time.Second,
		"session resume":   lifecycle.RoomWait + 5*time.Second,
		"session commit":   sessionGitLimit,
		"session rewind":   sessionGitLimit,
		"session merge":    sessionMergeLimit,
		"session delegate": sessionSpawnLimit,
		"session fanout":   sessionSpawnLimit,
		"session fork":     sessionSpawnLimit,
		"models refresh":   modelsRefreshLimit,
		"mcp restart":      mcpregistry.SignInWait + provision.OperationTimeout,
		"session seed":     oneShotLimit,
	}
	for path, d := range want {
		got := bounds[path]
		if got == nil {
			t.Errorf("commands --json omits bound for %q", path)
			continue
		}
		if *got != int64(d) {
			t.Errorf("bound of %q = %v, want %v", path, time.Duration(*got), d)
		}
	}
	if _, ok := bounds["session shell"]; !ok {
		t.Fatal("session shell missing from commands --json")
	}
}

func TestDeclaredBoundsAreTheSumOfTheirNamedTerms(t *testing.T) {
	bounds := declaredBounds(t)
	spawn := []time.Duration{lifecycle.RoomWait, workplace.CloneTimeout}
	rounds := fleet.DefaultRounds()
	terms := map[string][]time.Duration{
		"host check":       {rounds.Version, rounds.Reach, rounds.Probe},
		"host add":         {contracts.DefaultBound, service.BuildTimeout, 5 * time.Minute},
		"session shell":    {approval.MaxWait, shell.Timeout},
		"session move":     {relocation.WaitLimit, relocation.RunLimit},
		"session create":   {lifecycle.RoomWait, workplace.CloneTimeout, 5 * time.Second},
		"session resume":   {lifecycle.RoomWait, 5 * time.Second},
		"host provision":   {service.BuildTimeout, 5 * time.Minute},
		"session merge":    {sessionGitLimit, sessionGitLimit},
		"session delegate": spawn,
		"session fanout":   spawn,
		"session fork":     spawn,
		"session seed":     {oneshot.MaxTimeout, oneshot.ConsolidationTimeout, 2 * oneshot.JoinGrace, persistWriteGrace},
		"mcp restart":      {mcpregistry.SignInWait, provision.OperationTimeout},
		"approve mode":     {provision.OperationTimeout, provision.RefreshMargin},
		"approve ask":      {approval.MaxWait, approval.DeskMargin},
	}
	for path, parts := range terms {
		var sum time.Duration
		for _, d := range parts {
			sum += d
		}
		got := bounds[path]
		if got == nil {
			t.Errorf("commands --json omits bound for %q", path)
			continue
		}
		if *got != int64(sum) {
			t.Errorf("bound of %q = %v, want the sum of its terms %v", path, time.Duration(*got), sum)
		}
	}
}
