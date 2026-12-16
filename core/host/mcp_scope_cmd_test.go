package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeRefresher struct {
	session string
	calls   int
	err     error
	store   *state.State
}

func (f *fakeRefresher) ChangeMCPUse(_ context.Context, change func() error) error {
	previous := f.store.CaptureMCPUse()
	if err := change(); err != nil {
		return err
	}
	f.calls++
	if f.err == nil {
		return nil
	}
	if err := f.store.RestoreMCPUse(previous); err != nil {
		return err
	}
	return &manager.MCPRefreshError{Session: f.session, Err: f.err}
}

func scopeRegistry(t *testing.T, probe mcpProbe, refresher mcpRefresher) (map[string]contracts.Cmd, *state.State) {
	t.Helper()
	useVaultState(t)
	store := state.NewState(t.TempDir() + "/state.json")
	if refresher == nil {
		refresher = &fakeRefresher{}
	}
	if fake, ok := refresher.(*fakeRefresher); ok {
		fake.store = store
	}
	agents := singleAgent{name: "builder", home: t.TempDir()}
	cmds := make(map[string]contracts.Cmd)
	verbs := mustCmds(mcpRegistryVerbs(clitext.NewMessages(), func() i18n.Language { return i18n.English }, store, probe, agents, refresher, testKeeper(t), nil))
	for index := range verbs {
		cmd := &verbs[index]
		cmds[cmd.Path[1]] = *cmd
	}
	return cmds, store
}

func registerScopeDocs(t *testing.T, cmds map[string]contracts.Cmd) {
	t.Helper()
	if _, err := runMCP(t, cmds, verbMCPAdd, map[string]string{paramName: "docs", paramMCPCmd: "docs-mcp"}); err != nil {
		t.Fatal(err)
	}
}

func weightedProbe(context.Context, agent.MCPServer) mcpweight.Result {
	return mcpweight.Result{Name: "docs", Transport: "stdio", Measured: true, Tools: 3, Bytes: 120, Tokens: 40}
}

func TestMCPEnableForAgentAddsTheServerToItsSet(t *testing.T) {
	cmds, store := scopeRegistry(t, fakeProbe("", false), nil)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramAgent: "builder"}); err != nil {
		t.Fatal(err)
	}
	agentUses, _ := store.MCPUseSnapshot()
	if !slices.Contains(agentUses["builder"], "docs") {
		t.Fatalf("agent sets = %v, want docs in the set of builder", agentUses)
	}
}

func TestMCPDisableForAgentRemovesTheServerFromItsSet(t *testing.T) {
	cmds, store := scopeRegistry(t, fakeProbe("", false), nil)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramAgent: "builder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPDisable, map[string]string{paramName: "docs", paramAgent: "builder"}); err != nil {
		t.Fatal(err)
	}
	agentUses, _ := store.MCPUseSnapshot()
	if slices.Contains(agentUses["builder"], "docs") {
		t.Fatalf("agent sets = %v, want docs removed from builder", agentUses)
	}
}

func TestMCPUseForAnUnknownAgentIsRefused(t *testing.T) {
	cmds, _ := scopeRegistry(t, fakeProbe("", false), nil)
	registerScopeDocs(t, cmds)
	_, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramAgent: "ghost"})
	if err == nil {
		t.Fatal("enable for an unknown agent must fail")
	}
}

func TestMCPUseNamingTwoScopesIsRefusedAndChangesNothing(t *testing.T) {
	cmds, store := scopeRegistry(t, fakeProbe("", false), nil)
	registerScopeDocs(t, cmds)
	args := map[string]string{paramName: "docs", paramAgent: "builder", paramMCPDefault: "true"}
	if _, err := runMCP(t, cmds, verbMCPEnable, args); err == nil {
		t.Fatal("enable naming an agent and the default set must fail")
	}
	agentUses, defaults := store.MCPUseSnapshot()
	if len(agentUses) != 0 || len(defaults) != 0 {
		t.Fatalf("sets = %v / %v, want nothing changed", agentUses, defaults)
	}
}

func TestMCPEnableForAgentRegeneratesTheLiveSessions(t *testing.T) {
	refresher := &fakeRefresher{}
	cmds, _ := scopeRegistry(t, fakeProbe("", false), refresher)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramAgent: "builder"}); err != nil {
		t.Fatal(err)
	}
	if refresher.calls != 1 {
		t.Fatalf("regenerations = %d, want the sessions of the agent regenerated once", refresher.calls)
	}
}

func TestMCPEnableForAgentFailsWhenARegenerationFails(t *testing.T) {
	refresher := &fakeRefresher{session: "s1", err: errors.New("regeneration refused")}
	cmds, store := scopeRegistry(t, fakeProbe("", false), refresher)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramAgent: "builder"}); err == nil {
		t.Fatal("an agent set whose regeneration fails must report the failure")
	}
	agentUses, _ := store.MCPUseSnapshot()
	if slices.Contains(agentUses["builder"], "docs") {
		t.Fatalf("agent sets = %v, want the change reverted", agentUses)
	}
}

func TestMCPEnableDefaultRegeneratesTheLiveSessions(t *testing.T) {
	refresher := &fakeRefresher{}
	cmds, _ := scopeRegistry(t, fakeProbe("", false), refresher)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramMCPDefault: "true"}); err != nil {
		t.Fatal(err)
	}
	if refresher.calls != 1 {
		t.Fatalf("regenerations = %d, want the default set change regenerated once", refresher.calls)
	}
}

func TestMCPEnableDefaultAddsTheServerToTheDefaultSet(t *testing.T) {
	cmds, store := scopeRegistry(t, fakeProbe("", false), nil)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramMCPDefault: "true"}); err != nil {
		t.Fatal(err)
	}
	_, defaults := store.MCPUseSnapshot()
	if !slices.Contains(defaults, "docs") {
		t.Fatalf("default set = %v, want docs", defaults)
	}
}

func TestMCPDisableForSessionCutsTheServerAndRegeneratesTheSession(t *testing.T) {
	refresher := &fakeRefresher{}
	cmds, store := scopeRegistry(t, fakeProbe("", false), refresher)
	registerScopeDocs(t, cmds)
	if err := store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "s1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPDisable, map[string]string{paramName: "docs", paramSession: "s1"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := store.FindSession("s1")
	if !slices.Contains(sess.MCPOff, "docs") {
		t.Fatalf("session cuts = %v, want docs cut", sess.MCPOff)
	}
	if refresher.calls != 1 {
		t.Fatalf("regenerations = %d, want one regeneration of s1", refresher.calls)
	}
}

func TestMCPSessionCutIsRevertedWhenRegenerationFails(t *testing.T) {
	refresher := &fakeRefresher{session: "s1", err: errors.New("regeneration refused")}
	cmds, store := scopeRegistry(t, fakeProbe("", false), refresher)
	registerScopeDocs(t, cmds)
	if err := store.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "s1"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := runMCP(t, cmds, verbMCPDisable, map[string]string{paramName: "docs", paramSession: "s1"}); err == nil {
		t.Fatal("a session cut whose regeneration fails must report the failure")
	}
	sess, _ := store.FindSession("s1")
	if slices.Contains(sess.MCPOff, "docs") {
		t.Fatalf("session cuts = %v, want the cut reverted", sess.MCPOff)
	}
}

func TestMCPSessionUseOfAnUnknownSessionIsRefused(t *testing.T) {
	refresher := &fakeRefresher{}
	cmds, _ := scopeRegistry(t, fakeProbe("", false), refresher)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPDisable, map[string]string{paramName: "docs", paramSession: "ghost"}); err == nil {
		t.Fatal("cut for an unknown session must fail")
	}
	if refresher.calls != 0 {
		t.Fatalf("regenerations = %d, want none for an unknown session", refresher.calls)
	}
}

func TestMCPRestartRecordsTheWeightOfAMeasuredServer(t *testing.T) {
	cmds, store := scopeRegistry(t, weightedProbe, nil)
	registerScopeDocs(t, cmds)
	if _, err := runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	got, _ := store.FindMCPServer("docs")
	if got.Weight == nil || got.Weight.Tools != 3 || got.Weight.Bytes != 120 || got.Weight.Tokens != 40 {
		t.Fatalf("weight = %+v, want 3 tools, 120 bytes, 40 tokens", got.Weight)
	}
}

func TestMCPListShowsWeightAndUse(t *testing.T) {
	cmds, _ := scopeRegistry(t, weightedProbe, nil)
	registerScopeDocs(t, cmds)
	list, err := runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "not measured yet") {
		t.Fatalf("list = %q, want the weight shown as not measured before a restart", list)
	}
	if _, err = runMCP(t, cmds, verbMCPRestart, map[string]string{paramName: "docs"}); err != nil {
		t.Fatal(err)
	}
	if _, err = runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramAgent: "builder"}); err != nil {
		t.Fatal(err)
	}
	if _, err = runMCP(t, cmds, verbMCPEnable, map[string]string{paramName: "docs", paramMCPDefault: "true"}); err != nil {
		t.Fatal(err)
	}
	list, err = runMCP(t, cmds, verbMCPList, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 tools, 120 bytes, 40 tokens", "agents: builder", "default: sessions without agent"} {
		if !strings.Contains(list, want) {
			t.Fatalf("list = %q, want %q", list, want)
		}
	}
}
