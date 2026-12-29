package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func hubWith(t *testing.T, path []string, got *command.Input) *hub {
	t.Helper()
	return hubRunning(t, path, func(_ context.Context, in command.Input) (contracts.Result, error) {
		*got = in
		return contracts.DataResult("ok"), nil
	})
}

func hubRunning(t *testing.T, path []string, run func(context.Context, command.Input) (contracts.Result, error)) *hub {
	t.Helper()
	sessionTab := idleTable()
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := idleSupervisor(ctx, t)
	r := cli.NewRegistry(clitext.NewMessages())
	if len(path) != 2 {
		t.Fatalf("hubRunning mounts a family and a verb, got %v", path)
	}
	mountTestFamily(t, r, path[0], command.Leaf(mustName(t, path[1]), contracts.EffectWrite, run).Param("name", clitext.CmdParamSessionName, true).Help(clitext.CmdParamHealthDeep))
	h := newHub(hubNeeds{store: st, bridges: sup, partDir: t.TempDir(), reg: r, approvals: approvalTab, sessions: sessionTab, writes: config.PluginWritesAllow, runtime: isolatedRuntimeDir(t)})
	return h
}

func TestContributedCommandDoesNotBlockTheHub(t *testing.T) {
	sessionTab := idleTable()
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	entered, release := make(chan struct{}), make(chan struct{})
	r := cli.NewRegistry(clitext.NewMessages())
	slow := command.Leaf(mustName(t, "read"), contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		close(entered)
		<-release
		return contracts.DataResult("slow"), nil
	}).Access(contracts.ResourceConnection).Help(clitext.CmdParamHealthDeep)
	quick := command.Leaf(mustName(t, "list"), contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.DataResult("quick"), nil
	}).Help(clitext.CmdParamHealthDeep)
	if err := r.Mount(command.PluginRoot(), command.Family(mustName(t, "plug"), contracts.RoleOperator, slow)); err != nil {
		t.Fatal(err)
	}
	mountTestFamily(t, r, "session", quick)
	h := newHub(hubNeeds{store: state.NewState(t.TempDir() + "/s.json"), bridges: idleSupervisor(ctx, t), partDir: t.TempDir(), reg: r, approvals: approvalTab, sessions: sessionTab, writes: config.PluginWritesAllow, runtime: isolatedRuntimeDir(t)})

	defer close(release)
	go func() {
		_, dispatchErr := h.Dispatch(WithLocalOperator(ctx), []string{"plug", "read"})
		obs.LogCleanup(dispatchErr)
	}()
	select {
	case <-entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the plugin verb never started")
	}

	type listing struct {
		out string
		err error
	}
	done := make(chan listing, 1)
	go func() {
		out, err := dispatchText(WithLocalOperator(ctx), h, []string{"session", "list"})
		done <- listing{out: out, err: err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("session list: %v", got.err)
		}
		if got.out != "quick" {
			t.Fatalf("session list = %q", got.out)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("a built-in blocked behind an in-flight plugin verb")
	}
}

func TestSessionSeedRegisteredRequiresNameAndTask(t *testing.T) {
	reg, err := NewRegistry(context.Background(), clitext.NewMessages(), nil, Options{Runtime: testRuntime(t), Instance: instance.Request{Instance: instance.Setting{Value: "inst"}}, StatePath: t.TempDir() + "/s.json"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"session", "seed", "--name", "solo"}); err == nil || !strings.Contains(err.Error(), "missing required --task") {
		t.Fatal("expected error: missing required --task")
	}
}

func TestHubCreateMapsSpecToTypedInput(t *testing.T) {
	var got command.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	if _, err := h.Create(context.Background(), gateway.CreateSession{
		Name: "main", Project: "alpha", Gateways: []string{"chat", "terminal"},
		TerminalOnly: true, Shared: true, Agent: "bishop", ConsolidateEvery: 3, Base: "session/a",
		MemoryProject: "neublox", MemoryAgent: "tui", ProjectPinned: true,
	}); err != nil {
		t.Fatal(err)
	}
	if got.Get("name") != "main" || got.Get("project") != "alpha" || got.Get("agent") != "bishop" {
		t.Fatalf("string fields not mapped: %+v", got.Args)
	}
	if got.Get("base") != "session/a" {
		t.Fatalf("base not mapped: %q", got.Get("base"))
	}
	if got.Get("gateways") != "chat,terminal" {
		t.Fatalf("gateways not joined: %q", got.Get("gateways"))
	}
	if !got.Bool("terminal-only") || !got.Bool("shared") {
		t.Fatalf("bool flags not mapped: %+v", got.Args)
	}
	if got.Get("consolidate-every") != "3" {
		t.Fatalf("consolidate_every not mapped: %q", got.Get("consolidate-every"))
	}
	if got.Get("memory-project") != "neublox" || got.Get("memory-agent") != "tui" {
		t.Fatalf("memory roots not mapped: %+v", got.Args)
	}
	if !got.Bool("project-pinned") {
		t.Fatalf("project-pinned not mapped: %+v", got.Args)
	}
}

func TestHubCreateOmitsUnsetFields(t *testing.T) {
	var got command.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	if _, err := h.Create(context.Background(), gateway.CreateSession{Name: "main"}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"project", "gateways", "agent", "shared", "terminal-only", "consolidate-every", "base", "memory-project", "memory-agent", "project-pinned"} {
		if _, ok := got.Args[k]; ok {
			t.Fatalf("unset field %q must be absent, got %q", k, got.Args[k])
		}
	}
}

func TestHubCloseMapsNameAndForce(t *testing.T) {
	var got command.Input
	h := hubWith(t, []string{"session", "close"}, &got)
	if _, err := h.Close(context.Background(), "demo", true); err != nil {
		t.Fatal(err)
	}
	if got.Get("name") != "demo" || !got.Bool("force") {
		t.Fatalf("close did not map name/force: %+v", got.Args)
	}
}

func TestHubCloseOmitsForceWhenFalse(t *testing.T) {
	var got command.Input
	h := hubWith(t, []string{"session", "close"}, &got)
	if _, err := h.Close(context.Background(), "demo", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Args["force"]; ok {
		t.Fatalf("force must be absent when false: %+v", got.Args)
	}
}

func TestHubDispatchSetSource(t *testing.T) {
	sessionTab := idleTable()
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := idleSupervisor(ctx, t)
	o := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan"}
	reg, _, err := buildTestRegistry(ctx, o, st, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(hubNeeds{store: st, bridges: sup, partDir: t.TempDir(), reg: reg, approvals: approvalTab, sessions: sessionTab, writes: config.PluginWritesAllow, runtime: isolatedRuntimeDir(t)})

	if _, err := h.Dispatch(WithLocalOperator(ctx), []string{"set", "source", "--path", "/src/x"}); err != nil {
		t.Fatal(err)
	}
	if st.SourceDir() != "/src/x" {
		t.Fatalf("dispatch did not persist source: %q", st.SourceDir())
	}
}

func newTestHub(t *testing.T, adjustments ...func(*hubNeeds)) *hub {
	t.Helper()
	sessionTab := idleTable()
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := idleSupervisor(ctx, t)
	partDir := t.TempDir()
	h := newHub(adjusted(hubNeeds{store: st, bridges: sup, partDir: partDir, reg: cli.NewRegistry(clitext.NewMessages()), approvals: approvalTab, sessions: sessionTab, writes: config.PluginWritesAllow, infos: testInfos(st, partDir), runtime: isolatedRuntimeDir(t)}, adjustments))
	t.Cleanup(func() { closeHubSink(t, h) })
	t.Cleanup(h.presence.StopLive)
	return h
}

func TestHubSessionsSnapshot(t *testing.T) {
	h := newTestHub(t)
	if got := h.Sessions(); len(got) != 0 {
		t.Fatalf("empty hub should report no sessions, got %+v", got)
	}
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", ChannelID: "c1", Type: "text", Gateways: []string{"chat"}}, nil); err != nil {
		t.Fatal(err)
	}
	got := h.Sessions()
	if len(got) != 1 || got[0].Name != "demo" || got[0].ChannelID != "c1" || got[0].Type != "text" {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
	persisted, ok := h.st.FindSession("demo")
	if !ok || persisted.Incarnation == "" || got[0].Incarnation != persisted.Incarnation {
		t.Fatalf("incarnation not surfaced: persisted=%+v snapshot=%+v", persisted, got[0])
	}
	if len(got[0].Gateways) != 1 || got[0].Gateways[0] != "chat" {
		t.Fatalf("gateways not surfaced: %+v", got[0].Gateways)
	}
}

func TestHubStillSatisfiesSessionControl(_ *testing.T) {
	var _ gateway.SessionControl = (*hub)(nil)
}

func TestReposListsLocalCheckoutsOnly(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "myproj", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "notrepo"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := workspaceRepos(ws)
	if len(got) != 1 || got[0].Name != "myproj" || !got[0].Local {
		t.Fatalf("workspaceRepos(%q) = %+v, want one local myproj", ws, got)
	}
}

func TestReposOnAnUnsetWorkspaceIsEmpty(t *testing.T) {
	if got := workspaceRepos(""); got != nil {
		t.Fatalf("workspaceRepos(\"\") = %+v, want nil", got)
	}
}

func TestRemoteReposNamesEachEntryByItsFullName(t *testing.T) {
	got := remoteRepos([]forge.Repo{
		{FullName: "octo/one", CloneURL: "https://forge.example.test/octo/one.git", Desc: "gh"},
		{FullName: "octo/two", CloneURL: "git@forge.example.test:octo/two.git", Desc: "ssh"},
	})
	want := []gateway.RepoRef{
		{Name: "octo/one", Description: "gh"},
		{Name: "octo/two", Description: "ssh"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("remoteRepos = %+v, want %+v", got, want)
	}
}

func TestRemoteReposSkipsAnEntryWithoutAName(t *testing.T) {
	got := remoteRepos([]forge.Repo{
		{FullName: "", CloneURL: "https://forge.example.test/octo/anon.git", Desc: "anon"},
		{FullName: "octo/one", CloneURL: "https://forge.example.test/octo/one.git", Desc: "gh"},
	})
	if len(got) != 1 || got[0].Name != "octo/one" || got[0].Description != "gh" {
		t.Fatalf("remoteRepos = %+v, want only octo/one", got)
	}
}

func TestReposWithNoForgePluginListsLocalCheckoutsOnly(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "myproj", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := newTestHub(t)
	if err := h.st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}

	repos, err := h.Repos(context.Background())
	if err != nil {
		t.Fatalf("Repos err = %v, want none", err)
	}
	if len(repos) != 1 || repos[0].Name != "myproj" || !repos[0].Local {
		t.Fatalf("Repos = %+v, want only the local myproj", repos)
	}
}

type notConnectedForge struct{ contractsforge.Forge }

func (notConnectedForge) Repositories(context.Context, contractsforge.PageRequest) (contractsforge.Page[contractsforge.Repo], error) {
	return contractsforge.Page[contractsforge.Repo]{}, contractsforge.ErrNotConnected
}

type failingForge struct{ contractsforge.Forge }

func (failingForge) Repositories(context.Context, contractsforge.PageRequest) (contractsforge.Page[contractsforge.Repo], error) {
	return contractsforge.Page[contractsforge.Repo]{}, errors.New("forge unreachable")
}

func testForgePlugin(fake contractsforge.Forge) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: sessionforgetest.ForgeKind, Category: contracts.CategoryForge},
		Forge: func(context.Context, contracts.PluginConfig, contracts.ForgeHost, contractsforge.Credentials) (contractsforge.Forge, error) {
			return fake, nil
		},
	}
}

func registerOnlyForgePlugin(t *testing.T, declared plugin.Plugin) {
	t.Helper()
	saved := plugin.Default
	plugin.Default = plugin.Registry{}
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Register(declared)
}

func workspaceWithLocalCheckout(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, "myproj", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return workspace
}

func TestReposWithForgeNotConnectedListsLocalCheckoutsWithoutWarning(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	registerOnlyForgePlugin(t, testForgePlugin(notConnectedForge{}))
	logs := warntest.CaptureDefaultLog(t)
	h := newTestHub(t)
	if err := h.st.SetWorkspace(workspaceWithLocalCheckout(t)); err != nil {
		t.Fatal(err)
	}

	repos, err := h.Repos(context.Background())
	if err != nil {
		t.Fatalf("Repos err = %v, want none", err)
	}
	if len(repos) != 1 || repos[0].Name != "myproj" || !repos[0].Local {
		t.Fatalf("Repos = %+v, want only the local myproj", repos)
	}
	if strings.Contains(logs.String(), "repos unavailable") {
		t.Fatalf("not connected logged a warning: %s", logs.String())
	}
}

func TestReposWhenTheForgeFailsLogsAWarning(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	registerOnlyForgePlugin(t, testForgePlugin(failingForge{}))
	logs := warntest.CaptureDefaultLog(t)
	h := newTestHub(t, func(needs *hubNeeds) { needs.forges = testConnectorHost(t, "octo", "gh-octo") })
	if err := h.st.SetWorkspace(workspaceWithLocalCheckout(t)); err != nil {
		t.Fatal(err)
	}

	if _, err := h.Repos(context.Background()); err != nil {
		t.Fatalf("Repos err = %v, want none", err)
	}
	if !strings.Contains(logs.String(), "repos unavailable") {
		t.Fatalf("a failing forge logged no warning: %q", logs.String())
	}
}

func TestHubSessionsReportTheSessionLanguage(t *testing.T) {
	h := newTestHub(t)
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "fr", ChannelID: "c1", Language: "fr"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "unset", ChannelID: "c2"}, nil); err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]contracts.SessionInfo)
	for _, info := range h.Sessions() {
		byName[info.Name] = info
	}
	if got := byName["fr"].Language; got != i18n.French {
		t.Fatalf("session fr Language = %v, want %v", got, i18n.French)
	}
	if got := byName["unset"].Language; got != 0 {
		t.Fatalf("session without a language Language = %v, want zero", got)
	}
}

func testConnectorHost(t *testing.T, name, secret string) *hosted.Families {
	t.Helper()
	catalog := connectors.Open(t.TempDir(), sessionforgetest.ForgeKind)
	added := connectors.Instance{Name: name, Kind: connectorstest.KindKeyed}
	if err := catalog.Add(t.Context(), added, map[string]string{"secret": secret}, "secret"); err != nil {
		t.Fatalf("Add(%s): %v", name, err)
	}
	fake := connectorstest.New(t, sessionforgetest.ForgeKind)
	fake.UseKeyedHost("forge.example.test")
	return hostOfService(connectors.NewService(catalog, fake.Connector()))
}

func TestReconcilingServesTheRecordedSessionsAndNoOther(t *testing.T) {
	h := newTestHub(t)
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "live1", ChannelID: "c1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		h.presence.Reconcile(t.Context())
		if !isServed(t, h, "live1") {
			t.Fatal("reconciling did not bring the recorded session live")
		}
	}

	if _, err := h.st.RemoveSession("live1"); err != nil {
		t.Fatal(err)
	}
	h.presence.Reconcile(t.Context())
	if isServed(t, h, "live1") {
		t.Fatal("reconciling did not end the removed session")
	}
}
