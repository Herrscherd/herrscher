package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func hubWith(t *testing.T, path []string, got *contracts.Input) *hub {
	t.Helper()
	return hubRunning(t, path, func(_ context.Context, in contracts.Input) (contracts.Result, error) {
		*got = in
		return contracts.DataResult("ok"), nil
	})
}

func hubRunning(t *testing.T, path []string, run func(context.Context, contracts.Input) (contracts.Result, error)) *hub {
	t.Helper()
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	r := cli.NewRegistry(clitext.NewMessages())
	if len(path) != 2 {
		t.Fatalf("hubRunning mounts a family and a verb, got %v", path)
	}
	mountTestFamily(t, r, path[0], contracts.Leaf(mustName(t, path[1]), contracts.EffectWrite, run).Param("name", clitext.CmdParamSessionName, true).Help(clitext.CmdParamHealthDeep))
	h := newHub(st, sup, nil, t.TempDir(), r, nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)
	return h
}

func TestContributedCommandDoesNotBlockTheHub(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	entered, release := make(chan struct{}), make(chan struct{})
	r := cli.NewRegistry(clitext.NewMessages())
	slow := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) {
		close(entered)
		<-release
		return contracts.DataResult("slow"), nil
	}).Access(contracts.ResourceConnection).Help(clitext.CmdParamHealthDeep)
	quick := contracts.Leaf(mustName(t, "list"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("quick"), nil
	}).Help(clitext.CmdParamHealthDeep)
	if err := r.Mount(contracts.PluginRoot(), contracts.Family(mustName(t, "plug"), contracts.RoleOperator, slow)); err != nil {
		t.Fatal(err)
	}
	mountTestFamily(t, r, "session", quick)
	h := newHub(state.NewState(t.TempDir()+"/s.json"),
		supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil), nil, t.TempDir(), r, nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)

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
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	if _, err := h.Create(context.Background(), contracts.CreateSession{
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
	var got contracts.Input
	h := hubWith(t, []string{"session", "create"}, &got)
	if _, err := h.Create(context.Background(), contracts.CreateSession{Name: "main"}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"project", "gateways", "agent", "shared", "terminal-only", "consolidate-every", "base", "memory-project", "memory-agent", "project-pinned"} {
		if _, ok := got.Args[k]; ok {
			t.Fatalf("unset field %q must be absent, got %q", k, got.Args[k])
		}
	}
}

func TestHubCloseMapsNameAndForce(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "close"}, &got)
	if _, err := h.Close(context.Background(), "demo", true); err != nil {
		t.Fatal(err)
	}
	if got.Get("name") != "demo" || !got.Bool("force") {
		t.Fatalf("close did not map name/force: %+v", got.Args)
	}
}

func TestHubCloseOmitsForceWhenFalse(t *testing.T) {
	var got contracts.Input
	h := hubWith(t, []string{"session", "close"}, &got)
	if _, err := h.Close(context.Background(), "demo", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Args["force"]; ok {
		t.Fatalf("force must be absent when false: %+v", got.Args)
	}
}

func TestHubDispatchSetSource(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	o := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan"}
	reg, _, err := buildTestRegistry(ctx, o, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	h := newHub(st, sup, nil, t.TempDir(), reg, nil, approvalTab, sessionTab, config.PluginWritesAllow)
	h.runtime = isolatedRuntimeDir(t)

	if _, err := h.Dispatch(WithLocalOperator(ctx), []string{"set", "source", "--path", "/src/x"}); err != nil {
		t.Fatal(err)
	}
	if st.SourceDir() != "/src/x" {
		t.Fatalf("dispatch did not persist source: %q", st.SourceDir())
	}
}

func newTestHub(t *testing.T, opts ...hubOption) *hub {
	t.Helper()
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	h := newHub(st, sup, nil, t.TempDir(), cli.NewRegistry(clitext.NewMessages()), nil, approvalTab, sessionTab, config.PluginWritesAllow, opts...)
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(func() { closeHubSink(t, h) })
	t.Cleanup(h.stopLive)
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

func TestReconcileStaysSilentOnceTheHubIsClosed(t *testing.T) {
	var printed bytes.Buffer
	h := newTestHub(t, withWarnings(&printed))
	for _, name := range []string{"alpha", "beta"} {
		if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, Incarnation: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	h.stopLive()
	h.reconcile(t.Context())
	closeHubSink(t, h)
	if printed.Len() != 0 {
		t.Fatalf("reconcile on a closed hub printed %q, want no warning", printed.String())
	}
}

func TestHubReconcileGoLiveGoDead(t *testing.T) {
	h := newTestHub(t)
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "live1", ChannelID: "c1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context())
	h.mu.Lock()
	_, up := h.live["live1"]
	h.mu.Unlock()
	if !up {
		t.Fatal("reconcile did not bring the persisted session live")
	}

	h.reconcile(t.Context())
	h.mu.Lock()
	n := len(h.live)
	h.mu.Unlock()
	if n != 1 {
		t.Fatalf("reconcile not idempotent; live=%d", n)
	}

	if _, err := h.st.RemoveSession("live1"); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context())
	h.mu.Lock()
	_, stillUp := h.live["live1"]
	h.mu.Unlock()
	if stillUp {
		t.Fatal("reconcile did not tear down the removed session")
	}
}

type stubForgetCoord struct{ forgotten []string }

func (s *stubForgetCoord) Handoff(context.Context, contracts.HandoffRequest) (string, error) {
	return "", nil
}

func (s *stubForgetCoord) Delegate(context.Context, contracts.DelegateRequest) (string, error) {
	return "", nil
}

func (s *stubForgetCoord) Report(context.Context, contracts.ReportRequest) (string, error) {
	return "", nil
}

func (s *stubForgetCoord) Merge(context.Context, contracts.MergeRequest) (string, error) {
	return "", nil
}

func (s *stubForgetCoord) Seal(context.Context, contracts.SealRequest) (string, error) {
	return "", nil
}

func (s *stubForgetCoord) FanOut(context.Context, contracts.FanOutRequest) ([]string, error) {
	return nil, nil
}

func (s *stubForgetCoord) Route(context.Context, contracts.RouteRequest) (string, string, error) {
	return "", "", nil
}
func (s *stubForgetCoord) forget(name string) { s.forgotten = append(s.forgotten, name) }

func TestGoDeadCallsForget(t *testing.T) {
	stub := &stubForgetCoord{}
	h := testHub(t, &hub{
		messages:      clitext.NewMessages(),
		warnings:      io.Discard,
		coordinator:   stub,
		live:          make(map[string]liveSession),
		teardownGrace: defaultTeardownGrace,
	})
	h.goDead("worker")
	if len(stub.forgotten) != 1 || stub.forgotten[0] != "worker" {
		t.Fatalf("goDead devrait appeler forget(\"worker\"): %v", stub.forgotten)
	}
}

func TestHubStillSatisfiesSessionControl(_ *testing.T) {
	var _ contracts.SessionControl = (*hub)(nil)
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
	want := []contracts.RepoRef{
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

type notConnectedForge struct{ contracts.Forge }

func (notConnectedForge) Repositories(context.Context, contracts.PageRequest) (contracts.Page[contracts.ForgeRepo], error) {
	return contracts.Page[contracts.ForgeRepo]{}, contracts.ErrForgeNotConnected
}

type failingForge struct{ contracts.Forge }

func (failingForge) Repositories(context.Context, contracts.PageRequest) (contracts.Page[contracts.ForgeRepo], error) {
	return contracts.Page[contracts.ForgeRepo]{}, errors.New("forge unreachable")
}

func testForgePlugin(fake contracts.Forge) contracts.Plugin {
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: sessionforgetest.ForgeKind, Category: contracts.CategoryForge},
		Forge: func(context.Context, contracts.PluginConfig, contracts.ForgeHost, contracts.ForgeCredentials) (contracts.Forge, error) {
			return fake, nil
		},
	}
}

func registerOnlyForgePlugin(t *testing.T, plugin contracts.Plugin) {
	t.Helper()
	saved := contracts.Default
	contracts.Default = contracts.Registry{}
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Register(plugin)
}

func recordDefaultLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	saved := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(saved) })
	return &logs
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
	logs := recordDefaultLogs(t)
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
	logs := recordDefaultLogs(t)
	h := newTestHub(t)
	h.forges = testConnectorHost(t, "octo", "gh-octo")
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

func testConnectorHost(t *testing.T, name, secret string) *connectorHost {
	t.Helper()
	catalog := connectors.Open(t.TempDir(), sessionforgetest.ForgeKind)
	instance := connectors.Instance{Name: name, Kind: connectorstest.KindKeyed}
	if err := catalog.Add(t.Context(), instance, map[string]string{"secret": secret}, "secret"); err != nil {
		t.Fatalf("Add(%s): %v", name, err)
	}
	fake := connectorstest.New(t, sessionforgetest.ForgeKind)
	fake.UseKeyedHost("forge.example.test")
	return hostOfService(connectors.NewService(catalog, fake.Connector()))
}
