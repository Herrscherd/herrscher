package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/skills"
)

func newSeedBackend(ctx context.Context, messages *hostMessages, sess state.Session, keys *keyproxy.Proxy) (contracts.Backend, error) {
	return newSeedBackendWithToken(ctx, messages, sess, keys, nil, newLimitsCache(), "", sessionMCPConfig{}, nil)
}

func vendorPrecedencePlugins() []contracts.Plugin {
	return []contracts.Plugin{
		{Manifest: contracts.Manifest{Kind: backendfixture.Kind}, Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) { return seedBackend{}, nil }},
		{Manifest: contracts.Manifest{Kind: "otherkind"}, Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) { return seedBackend{}, nil }},
		{Manifest: contracts.Manifest{Kind: "thirdkind"}, Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) { return seedBackend{}, nil }},
	}
}

type precedenceCase struct {
	name        string
	session     string
	env         string
	want        string
	wantUnknown bool
	wantErr     error
}

func (tt precedenceCase) check(t *testing.T, plugins []contracts.Plugin) {
	t.Helper()
	setBackendEnv(t, tt.env)
	desired := tt.session
	if desired == "" {
		desired = os.Getenv("HERRSCHER_BACKEND")
	}
	plugin, err := selectBackend(desired, plugins)
	switch {
	case tt.wantErr != nil:
		if !errors.Is(err, tt.wantErr) {
			t.Fatalf("selectBackend(%q) err = %v, want %v", desired, err, tt.wantErr)
		}
	case tt.wantUnknown:
		assertUnknownBackend(t, err, desired)
	case err != nil:
		t.Fatal(err)
	case plugin.Manifest.Kind != tt.want:
		t.Fatalf("selected kind = %q, want %q", plugin.Manifest.Kind, tt.want)
	}
}

func TestSelectBackendVendorPrecedence(t *testing.T) {
	plugins := vendorPrecedencePlugins()
	tests := []precedenceCase{
		{name: "explicit beats env", session: "thirdkind", env: "otherkind", want: "thirdkind"},
		{name: "env beats fallback", env: "otherkind", want: "otherkind"},
		{name: "no choice among several is refused", wantErr: errDefaultBackendUnset},
		{name: "unknown is an error", session: "fourthkind", env: "otherkind", wantUnknown: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, plugins)
		})
	}
}

func setBackendEnv(t *testing.T, value string) {
	t.Helper()
	if value == "" {
		logCleanup(os.Unsetenv("HERRSCHER_BACKEND"))
		return
	}
	t.Setenv("HERRSCHER_BACKEND", value)
}

func assertUnknownBackend(t *testing.T, err error, name string) {
	t.Helper()
	var unknown *UnknownError
	if !errors.As(err, &unknown) || unknown.Name != name {
		t.Fatalf("selectBackend error = %v, want an UnknownError for %q", err, name)
	}
}

func TestBuildBackendForSelectsByVendor(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)

	var built string
	makePlugin := func(kind string) contracts.Plugin {
		return contracts.Plugin{
			Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
			Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
				built = kind
				return seedBackend{}, nil
			},
		}
	}
	contracts.Default.Register(makePlugin(backendfixture.Kind))
	contracts.Default.Register(makePlugin("otherkind"))

	if _, err := BuildBackendFor(context.Background(), NewMessages(), BackendRequest{Vendor: "otherkind", Cmd: "otherkind --model gum-5.6"}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if built != "otherkind" {
		t.Fatalf("built %q, want otherkind", built)
	}
}

func TestBuildBackendForInfersVendorFromCmd(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	setBackendEnv(t, "")

	var built string
	backendfixture.DeclareWith(&contracts.Default, nil, func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
		built = backendfixture.Kind
		return seedBackend{}, nil
	})
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "otherkind", Category: contracts.CategoryBackend, Config: []contracts.Setting{{Key: "cmd", Default: "otherkind"}}},
		Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			built = "otherkind"
			return seedBackend{}, nil
		},
	})

	if _, err := BuildBackendFor(context.Background(), NewMessages(), BackendRequest{Cmd: "/usr/bin/" + backendfixture.Kind + " --model test-model --effort medium"}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if built != backendfixture.Kind {
		t.Fatalf("built %q, want %s: a vendorless session must run the backend its cmd names, not the first registered one", built, backendfixture.Kind)
	}
}

func TestNewSeedBackendResolvesRelativeWorktreeOnce(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)

	relative := filepath.Join(".herrscher-sessions", "instance", "worker")
	worker := filepath.Join(t.TempDir(), relative)
	if err := os.MkdirAll(worker, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(worker)

	var gotDir string
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "otherkind", Category: contracts.CategoryBackend},
		Backend: func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
			gotDir = cfg.Settings["dir"]
			return seedBackend{}, nil
		},
	})

	sess := state.Session{Vendor: "otherkind", Worktree: relative}
	if _, err := newSeedBackend(context.Background(), newHostMessages(), sess, nil); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	if gotDir != worker {
		t.Fatalf("backend dir = %q, want already-resolved absolute cwd %q", gotDir, worker)
	}
}

type seedSpyOrchestrator struct {
	consolidated bool
	closed       bool
}

func (s *seedSpyOrchestrator) Context(context.Context) string                          { return "" }
func (s *seedSpyOrchestrator) Observe(context.Context, contracts.Prompt, string) error { return nil }

func (s *seedSpyOrchestrator) Consolidate(context.Context) error {
	s.consolidated = true
	return nil
}

func (s *seedSpyOrchestrator) Close() error {
	s.closed = true
	return nil
}

func TestRunOneShotSeedWithConsolidatesAndCloses(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel"}
	spy := &seedSpyOrchestrator{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), spy, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if !spy.consolidated {
		t.Fatal("expected consolidation after the one-shot turn")
	}
	if !spy.closed {
		t.Fatal("expected orchestrator close after the one-shot turn")
	}
}

func TestRunOneShotSeedWithCoordinatesDelegateTrailer(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{reply: "travail préparé\n⟢ delegate: roblox-scripter " + trailerSeparator + " inspection en lecture seule"}, nil
	}

	sess := state.Session{Person: state.LocalPersonID, Name: "orchestrator", ChannelID: "channel"}
	coord := &recordingCoord{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "délègue", newTurnID(), nil, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend, coordinator: coord}); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	if len(coord.delegates) != 1 {
		t.Fatalf("delegate calls = %d, want 1", len(coord.delegates))
	}
	want := contracts.DelegateRequest{
		FromSession: "orchestrator",
		ToAgent:     "roblox-scripter",
		Task:        "inspection en lecture seule",
	}
	if got := coord.delegates[0]; got != want {
		t.Fatalf("delegate request = %+v, want %+v", got, want)
	}
}

func TestRunOneShotSeedCommandForwardsToLiveCoordinator(t *testing.T) {
	var gotPath string
	var gotArgv []string
	layout := testRuntime(t)
	forward := func(_ context.Context, path string, argv []string) (string, bool, error) {
		gotPath = path
		gotArgv = append([]string(nil), argv...)
		return "réponse live", true, nil
	}

	got, err := runOneShotSeedCommand(
		context.Background(), nil, "orchestrator", "lecture seule",
		"turn-test", oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages()}, nil, layout, "instance-test", forward,
	)
	if err != nil {
		t.Fatalf("runOneShotSeedCommand: %v", err)
	}
	if got != "réponse live" {
		t.Fatalf("reply = %q, want %q", got, "réponse live")
	}
	if want := CommandSocketPathIn(layout, "instance-test"); gotPath != want {
		t.Fatalf("command path = %q, want %q", gotPath, want)
	}
	wantArgv := []string{"session", "seed", "--name", "orchestrator", "--task", "lecture seule", "--turn-id", "turn-test"}
	if len(gotArgv) != len(wantArgv) {
		t.Fatalf("argv = %v, want %v", gotArgv, wantArgv)
	}
	for i := range wantArgv {
		if gotArgv[i] != wantArgv[i] {
			t.Fatalf("argv = %v, want %v", gotArgv, wantArgv)
		}
	}
}

func TestNewSeedBackendPropagatesSessionModelID(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	t.Setenv("HERRSCHER_ROUTE_POLICY", "")
	t.Setenv("NEUBLOX_GATEWAY_URL", "")
	t.Setenv("NEUBLOX_GATEWAY_TOKEN", "")

	sess := state.Session{Vendor: backendfixture.Kind, ModelID: "gum-gateway"}
	_, err := newSeedBackend(context.Background(), newHostMessages(), sess, nil)
	if err == nil {
		t.Fatal("newSeedBackend succeeded with a gateway-route model and no gateway credentials; want fail-closed error")
	}
	if !strings.Contains(err.Error(), "gateway") {
		t.Fatalf("error does not indicate the gateway credential path was reached: %v", err)
	}

	legacy := state.Session{Vendor: backendfixture.Kind}
	if _, err := newSeedBackend(context.Background(), newHostMessages(), legacy, nil); err != nil {
		t.Fatalf("legacy path (no ModelID) failed: %v", err)
	}
}

type seedBackend struct{ reply string }

func (b seedBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	if b.reply != "" {
		return b.reply, nil
	}
	return "reply", nil
}
func (seedBackend) Close() error { return nil }

type consolidateSpy struct {
	err         error
	called      bool
	ctxErr      error
	deadline    time.Time
	hasDeadline bool
}

func (c *consolidateSpy) Context(context.Context) string                          { return "" }
func (c *consolidateSpy) Observe(context.Context, contracts.Prompt, string) error { return nil }
func (c *consolidateSpy) Consolidate(ctx context.Context) error {
	c.called, c.ctxErr = true, ctx.Err()
	c.deadline, c.hasDeadline = ctx.Deadline()
	return c.err
}
func (c *consolidateSpy) Close() error { return nil }

type learnedSkillSpy struct {
	consolidateSpy

	skill contracts.Node
}

func (l *learnedSkillSpy) LearnedSkills(context.Context) ([]contracts.Node, error) {
	return []contracts.Node{l.skill}, nil
}

func TestASeedProjectsItsLearnedSkillsBeforeTheBackendStarts(t *testing.T) {
	worktree := t.TempDir()
	projected := filepath.Join(skills.LearnedRoots(worktree)[0], "brask-release", "SKILL.md")
	var seenAtSpawn bool
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		_, err := os.Stat(projected)
		seenAtSpawn = err == nil
		return seedBackend{}, nil
	}
	orch := &learnedSkillSpy{skill: contracts.Node{Key: "agents/alpha/skills/brask-release", Kind: contracts.KindSkill, Title: "release the Brask repository", Body: "Run make tag, then make ship ZONE=4."}}
	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel", Worktree: worktree}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), orch, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if !seenAtSpawn {
		t.Fatalf("%s absent when the backend started, so a one-shot never sees what its agent learned", projected)
	}
}

func TestASeedKeepsItsReplyWhenConsolidationFails(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{reply: "réponse gardée"}, nil
	}

	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel"}
	spy := &consolidateSpy{err: context.DeadlineExceeded}
	got, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), spy, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend, warnings: io.Discard})
	if err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if got != "réponse gardée" {
		t.Fatalf("reply = %q, want %q", got, "réponse gardée")
	}
}

func TestASeedConsolidatesOnItsOwnBudget(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel"}
	const turn = 10 * time.Second
	spy := &consolidateSpy{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), spy,
		oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend, timeout: turn}); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	if !spy.called {
		t.Fatal("expected Consolidate to run")
	}
	if spy.ctxErr != nil {
		t.Fatalf("consolidation ran on the turn's spent budget: %v", spy.ctxErr)
	}
	if !spy.hasDeadline || time.Until(spy.deadline) <= turn {
		t.Fatalf("consolidation budget = %v left (deadline set %v), want more than the turn's %v", time.Until(spy.deadline), spy.hasDeadline, turn)
	}
}

func TestASeedWithACadenceDoesNotConsolidateTwice(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel", ConsolidateEvery: 1}
	spy := &consolidateSpy{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), spy, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if spy.called {
		t.Fatal("expected no closing Consolidate when the orchestrator has a cadence")
	}
}

func TestASeedWhoseCadenceNeverFallsInOneTurnStillConsolidates(t *testing.T) {
	backend := func(context.Context, state.Session) (contracts.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: state.LocalPersonID, Name: "solo", ChannelID: "channel", ConsolidateEvery: 10}
	spy := &consolidateSpy{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", newTurnID(), spy, oneShotSeedRuntime{desk: seedDesk(t), persists: newPersistWrites(), messages: newHostMessages(), cliMessages: clitext.NewMessages(), backend: backend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if !spy.called {
		t.Fatal("a one-shot at the default cadence of 10 never reaches it, so it must consolidate at its end or learn nothing")
	}
}

func TestSeedBackendUsesTheStoredAccountThroughTheProxy(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	home := t.TempDir()
	t.Setenv("HOME", home)
	store := accounts.Store{Root: accounts.DefaultRoot(home)}
	name, err := contracts.ParseProfileName("perso")
	if err != nil {
		t.Fatal(err)
	}
	profileDir, err := store.Create(backendfixture.Kind, name)
	if err != nil {
		t.Fatal(err)
	}

	var seenKey atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seenKey.Store(request.Header.Get("Authorization"))
		writer.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	keys := keysWithUpstream(t, upstream.URL, map[string]string{"KEY_MAIN": "sk-main"})

	settings := registerBackendWithSettings(t, func() (contracts.Backend, error) { return seedBackend{}, nil })
	if _, err := newSeedBackend(context.Background(), newHostMessages(), state.Session{Vendor: backendfixture.Kind, Account: "perso"}, keys); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	env := contracts.ParseEnvSetting(settings()["env"])
	if got, want := env[backendfixture.SessionConfigEnv], filepath.Join(profileDir, proxyHomeDir, backendfixture.SessionConfigFile); got != want {
		t.Fatalf("%s = %q, want the config file in the stored account's proxy home %q", backendfixture.SessionConfigEnv, got, want)
	}
	token := env["TESTBACKEND_API_KEY"]
	if token == "" || token == "sk-main" {
		t.Fatalf("seed carries %q, want a grant token and never the real key", token)
	}
	if status := askProxy(t, env["TESTBACKEND_BASE_URL"], token); status != http.StatusOK {
		t.Fatalf("grant token status %d, want 200 through the proxy", status)
	}
	if got := seenKey.Load(); got != "Bearer sk-main" {
		t.Fatalf("upstream got key %v, want the real key injected by the proxy", got)
	}
}

func TestSeedBackendNeverCarriesTheGatewayTokenWithAProxy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_ROUTE_POLICY", "")
	t.Setenv("NEUBLOX_GATEWAY_URL", "https://gateway.example")
	t.Setenv("NEUBLOX_GATEWAY_TOKEN", "gateway-secret")
	keys := keysWithUpstream(t, "https://api.orchard.example", map[string]string{"KEY_MAIN": "sk-orchard"})

	var settings map[string]string
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareWith(&contracts.Default, nil, func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
		settings = cfg.Settings
		return seedBackend{}, nil
	})
	if _, err := newSeedBackend(context.Background(), newHostMessages(), state.Session{Vendor: backendfixture.Kind, ModelID: "gum-gateway"}, keys); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	for name, value := range contracts.ParseEnvSetting(settings["env"]) {
		if strings.Contains(value, "gateway-secret") {
			t.Fatalf("seed env %s carries the gateway token", name)
		}
	}
	if base := contracts.ParseEnvSetting(settings["env"])[backendfixture.BaseURLEnv]; !strings.HasPrefix(base, "http://127.0.0.1") {
		t.Fatalf("gateway base = %q, want the local key proxy", base)
	}
}

func TestConsolidationFailureIsWarnedInTheSessionLanguage(t *testing.T) {
	spy := &consolidateSpy{err: errors.New("disque plein")}
	var printed bytes.Buffer
	consolidateOneShot(context.Background(), spy, newSeedGate(newHostMessages(), "solo", &printed, fixedLanguageSource(i18n.French)), state.Session{Person: state.LocalPersonID, Name: "solo"}, newHostMessages(), &printed, fixedLanguageSource(i18n.French))
	if !spy.called {
		t.Fatal("consolidation was not attempted")
	}
	got := printed.String()
	if !strings.Contains(got, `session "solo" : consolidation après`) {
		t.Fatalf("consolidation failure printed %q, want the french warning", got)
	}
	if strings.Contains(got, "consolidate after") {
		t.Fatalf("consolidation failure fell back to english: %q", got)
	}
}

func TestPreferredBackendIsTheEnvironmentChoice(t *testing.T) {
	for env, want := range map[string]string{"": "", "otherkind": "otherkind", "thirdkind": "thirdkind"} {
		if got := PreferredBackend(func(string) string { return env }); got != want {
			t.Fatalf("PreferredBackend with HERRSCHER_BACKEND=%q = %q, want %q", env, got, want)
		}
	}
}

func TestSeveralBackendsWithoutAChoiceAreRefusedWhateverTheImportOrder(t *testing.T) {
	var registry contracts.Registry
	for _, kind := range []string{"thirdkind", backendfixture.Kind, "otherkind"} {
		registry.Register(contracts.Plugin{
			Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
			Backend:  func(context.Context, contracts.PluginConfig) (contracts.Backend, error) { return seedBackend{}, nil },
		})
	}
	if _, err := selectBackend(PreferredBackend(func(string) string { return "" }), registry.Backends()); !errors.Is(err, errDefaultBackendUnset) {
		t.Fatalf("selectBackend without a choice: err = %v, want errDefaultBackendUnset", err)
	}
}
