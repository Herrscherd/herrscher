package manage

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type fakeShell struct {
	replies map[string]fakeReply
	effect  func(setupCommand)
	calls   []setupCommand
	mu      sync.Mutex
}

type fakeReply struct {
	err error
	out string
}

func newShell() *fakeShell {
	return &fakeShell{replies: map[string]fakeReply{
		"banyan status":             {out: "in as max"},
		"cedar status":              {out: "in as tree"},
		"pine status":               {out: "in as forest"},
		"banyan -p " + trialPrompt:  {out: "OK\n"},
		"cedar exec " + trialPrompt: {out: "OK\n"},
		"cypress -p " + trialPrompt: {out: "OK\n"},
		"acacia models":             {out: "a b"},
	}}
}

func (shell *fakeShell) run(_ context.Context, cmd setupCommand) ([]byte, error) {
	shell.mu.Lock()
	defer shell.mu.Unlock()
	shell.calls = append(shell.calls, cmd)
	if shell.effect != nil {
		shell.effect(cmd)
	}
	reply := shell.replies[strings.Join(append([]string{cmd.name}, cmd.args...), " ")]
	if reply.err == nil && cmd.name == "go" && len(cmd.args) > 2 && cmd.args[0] == "build" && cmd.args[1] == "-o" {
		return []byte(reply.out), os.WriteFile(cmd.args[2], []byte(freshBuild), modeFile)
	}
	return []byte(reply.out), reply.err
}

const freshBuild = "fresh build"

func (shell *fakeShell) goCommands() []string {
	var lines []string
	for _, line := range shell.commands() {
		if strings.HasPrefix(line, "go ") {
			lines = append(lines, line)
		}
	}
	return lines
}

func (shell *fakeShell) commands() []string {
	shell.mu.Lock()
	defer shell.mu.Unlock()
	var lines []string
	for _, call := range shell.calls {
		lines = append(lines, strings.Join(append([]string{call.name}, call.args...), " "))
	}
	return lines
}

func testProber(shell *fakeShell) setupProber {
	return setupProber{run: shell.run, client: &http.Client{Transport: roundTrip(fixtureSite)}}
}

func fakeCatalog(context.Context, contracts.RoutePolicy) ([]modelcatalog.Entry, error) {
	return []modelcatalog.Entry{
		{ModelSpec: contracts.ModelSpec{ID: "banyan-large", Label: "Large"}, Vendor: kindBanyan},
		{ModelSpec: contracts.ModelSpec{ID: "pine-build", Label: "Pine"}, Vendor: kindPine},
		{ModelSpec: contracts.ModelSpec{ID: "acacia-fast", Label: "Acacia"}, Vendor: kindAcacia},
	}, nil
}

type setupHarness struct {
	model *setupModel
	shell *fakeShell
	env   string
}

func newHarness(t *testing.T, manifest []byte, screen setupScreen, env map[string]string) *setupHarness {
	t.Helper()
	return newHarnessWithForge(t, manifest, screen, env, &fakeForge{})
}

func newHarnessWithForge(t *testing.T, manifest []byte, screen setupScreen, env map[string]string, forge forgeLink) *setupHarness {
	t.Helper()
	shell := newShell()
	dir := t.TempDir()
	deps := setupDeps{
		modules: fixtureModules(),
		prober:  testProber(shell),
		forge:   forge,
		login: func(_ context.Context, path string, _ setupCommand) tea.Cmd {
			return func() tea.Msg { return loginDoneMsg{path: path} }
		},
		catalog:     fakeCatalog,
		run:         shell.run,
		envPath:     filepath.Join(dir, ".env"),
		hostDir:     dir,
		manifest:    manifest,
		binary:      filepath.Join(dir, binaryName),
		abandonWait: time.Minute,
		trialWait:   time.Minute,
	}
	if manifest != nil {
		if err := os.WriteFile(filepath.Join(dir, manifestFile), manifest, modeFile); err != nil {
			t.Fatal(err)
		}
	}
	getenv := func(key string) string { return env[key] }
	harness := &setupHarness{model: newSetupModel(testMessages(), deps, setupStart{ctx: t.Context(), getenv: getenv, screen: screen}), shell: shell, env: deps.envPath}
	harness.drive(harness.model.Init())
	return harness
}

func (harness *setupHarness) drive(cmd tea.Cmd) {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if next == nil {
			continue
		}
		switch message := next().(type) {
		case nil, tea.QuitMsg:
		case tea.BatchMsg:
			queue = append(queue, message...)
		default:
			_, follow := harness.model.Update(message)
			queue = append(queue, follow)
		}
	}
}

func (harness *setupHarness) press(press tea.KeyMsg) {
	_, cmd := harness.model.Update(press)
	harness.drive(cmd)
}

func (harness *setupHarness) enter() { harness.press(tea.KeyMsg{Type: tea.KeyEnter}) }

func (harness *setupHarness) typeText(text string) {
	harness.press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
}

func (harness *setupHarness) text(key clitext.Key) string {
	return msg(testMessages(), key, nil)
}

func (harness *setupHarness) focus(t *testing.T, match func(setupRow) bool) {
	t.Helper()
	for idx, row := range harness.model.selectable() {
		if match(row) {
			harness.model.cursor = idx
			harness.model.syncFocus()
			return
		}
	}
	t.Fatalf("screen %s has no such row", harness.model.screen)
}

func (harness *setupHarness) choose(t *testing.T, label string) {
	t.Helper()
	harness.focus(t, func(row setupRow) bool { return row.text == label })
	harness.enter()
}

func (harness *setupHarness) fill(t *testing.T, field, value string) {
	t.Helper()
	harness.focus(t, func(row setupRow) bool { return row.kind == rowField && row.field == field })
	harness.typeText(value)
}

func (harness *setupHarness) proceed(t *testing.T) {
	t.Helper()
	harness.choose(t, harness.text(clitext.SetupContinue))
}

func (harness *setupHarness) expectScreen(t *testing.T, want setupScreen) {
	t.Helper()
	if harness.model.screen != want {
		t.Fatalf("screen = %s, want %s", harness.model.screen, want)
	}
}

func (harness *setupHarness) envFile(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(harness.env)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	return string(data)
}

func TestQuickSetupOnBinaryHostChecksEverythingAndWritesTheSettings(t *testing.T) {
	harness := newHarness(t, nil, screenWelcome, nil)
	harness.choose(t, harness.text(clitext.SetupQuick))
	harness.expectScreen(t, screenHarbor)

	harness.fill(t, envHarborToken, "good-token")
	harness.fill(t, envHarborUser, "42")
	harness.choose(t, harness.text(textHarborProbe))
	if got := harness.model.probes[modHarbor]; got.state != probePassed || got.params[clitext.ParamName] != "herrscher-bot" {
		t.Fatalf("harbor probe = %+v, want passed as herrscher-bot", got)
	}
	harness.proceed(t)

	harness.expectScreen(t, screenBanyan)
	if got := harness.model.probes[modBanyan]; got.state != probePassed || got.params[clitext.ParamName] != "max" {
		t.Fatalf("banyan status = %+v, want signed in on max", got)
	}
	harness.proceed(t)

	harness.expectScreen(t, screenLedger)
	vault := t.TempDir()
	harness.fill(t, envLedgerDir, vault)
	harness.choose(t, harness.text(textLedgerProbe))
	if got := harness.model.probes[modLedger]; got.state != probePassed {
		t.Fatalf("ledger probe = %+v, want passed", got)
	}
	harness.proceed(t)

	harness.expectScreen(t, screenRoute)
	harness.choose(t, "banyan-large")
	harness.choose(t, harness.text(clitext.SetupLangFrench))
	harness.proceed(t)

	harness.expectScreen(t, screenReview)
	harness.choose(t, harness.text(clitext.SetupReviewSave))
	harness.expectScreen(t, screenInstall)
	if !harness.model.install.done {
		t.Fatalf("install not done: %+v", harness.model.install)
	}
	env := harness.envFile(t)
	for _, want := range []string{"HARBOR_TOKEN=good-token", "HARBOR_USER=42", "LEDGER_DIR=" + vault, envModel + "=banyan-large", envLanguage + "=fr"} {
		if !strings.Contains(env, want) {
			t.Errorf("env file = %q, want line %q", env, want)
		}
	}
	if len(harness.model.draft.edits) != 0 {
		t.Fatalf("edits left after a save: %v", harness.model.draft.edits)
	}
}

func TestHarborProbeReportsARefusedToken(t *testing.T) {
	harness := newHarness(t, nil, screenHarbor, nil)
	harness.fill(t, envHarborToken, "wrong")
	harness.choose(t, harness.text(textHarborProbe))
	if got := harness.model.probes[modHarbor]; got.state != probeFailed || got.key != textHarborRefused {
		t.Fatalf("probe = %+v, want refused", got)
	}
	harness.fill(t, envHarborToken, "x")
	if _, stale := harness.model.probes[modHarbor]; stale {
		t.Fatal("editing the token kept the old probe result")
	}
}

func TestBanyanSignInRunsTheLoginThenRechecks(t *testing.T) {
	harness := newHarness(t, nil, screenBanyan, nil)
	harness.shell.replies["banyan status"] = fakeReply{out: "out"}
	harness.drive(harness.model.statusCheck(harness.model.available.at(modBanyan)))
	if got := harness.model.probes[modBanyan]; got.key != clitext.SetupLoggedOut {
		t.Fatalf("status = %+v, want logged out", got)
	}
	harness.choose(t, harness.text(clitext.SetupLogin))
	if got := harness.model.probes[modBanyan]; got.key != clitext.SetupLoginUnfinished {
		t.Fatalf("after a login that did not sign in, probe = %+v, want unfinished", got)
	}
	harness.shell.replies["banyan status"] = fakeReply{out: "in as console"}
	harness.choose(t, harness.text(clitext.SetupLogin))
	if got := harness.model.probes[modBanyan]; got.state != probePassed || got.params[clitext.ParamName] != "console" {
		t.Fatalf("after login, probe = %+v, want signed in", got)
	}
}

func TestASignInListsTheModelsOfTheVendorAgain(t *testing.T) {
	harness := newHarness(t, nil, screenBanyan, nil)
	var relisted []string
	harness.model.deps.relist = func(_ context.Context, vendor string) error {
		relisted = append(relisted, vendor)
		return nil
	}
	harness.drive(harness.model.statusCheck(harness.model.available.at(modBanyan)))
	harness.shell.replies["banyan status"] = fakeReply{out: "out"}
	harness.choose(t, harness.text(clitext.SetupLogin))
	if len(relisted) != 0 {
		t.Fatalf("relisted %v without a sign-in, want nothing", relisted)
	}
	harness.shell.replies["banyan status"] = fakeReply{out: "in as max"}
	harness.choose(t, harness.text(clitext.SetupLogin))
	if !slices.Equal(relisted, []string{kindBanyan}) {
		t.Fatalf("relisted %v after the sign-in, want %s once", relisted, kindBanyan)
	}
}

func TestTheRouteScreenShowsTheModelsListedAfterASignIn(t *testing.T) {
	harness := newHarness(t, nil, screenRoute, nil)
	harness.model.route = routeModels{policy: contracts.RoutePolicy(harness.model.draft.value(envPolicy))}
	harness.drive(func() tea.Msg { return relistDoneMsg{} })
	if len(harness.model.route.entries) == 0 {
		t.Fatal("the route screen still shows the models known before the sign-in")
	}
	harness.drive(func() tea.Msg { return relistDoneMsg{err: errFixture} })
	if !errors.Is(harness.model.notice, errFixture) {
		t.Fatalf("notice = %v, want the listing that was not saved", harness.model.notice)
	}
}

func TestLoginWithoutTheCLISaysItIsMissing(t *testing.T) {
	harness := newHarness(t, nil, screenBanyan, nil)
	harness.model.deps.login = func(_ context.Context, path string, _ setupCommand) tea.Cmd {
		return func() tea.Msg { return loginDoneMsg{path: path, err: exec.ErrNotFound} }
	}
	harness.choose(t, harness.text(clitext.SetupLogin))
	if got := harness.model.probes[modBanyan]; got.key != clitext.SetupCLIMissing || got.params[clitext.ParamName] != kindBanyan {
		t.Fatalf("probe = %+v, want the banyan CLI missing", got)
	}
}

func TestBanyanAPIKeyIsCheckedAndWritten(t *testing.T) {
	harness := newHarness(t, nil, screenBanyan, nil)
	harness.choose(t, harness.text(clitext.SetupAPIKey))
	harness.fill(t, envBanyanKey, "bad-key")
	harness.choose(t, harness.text(clitext.SetupCheckKey))
	if got := harness.model.probes[modBanyan]; got.key != clitext.SetupKeyRefused {
		t.Fatalf("probe = %+v, want refused", got)
	}
	harness.focus(t, func(row setupRow) bool { return row.field == envBanyanKey })
	harness.press(tea.KeyMsg{Type: tea.KeyCtrlU})
	harness.typeText("good-key")
	harness.choose(t, harness.text(clitext.SetupCheckKey))
	if got := harness.model.probes[modBanyan]; got.key != clitext.SetupKeyAccepted {
		t.Fatalf("probe = %+v, want accepted", got)
	}
	if got := harness.model.draft.written()[envBanyanKey]; got != "good-key" {
		t.Fatalf("written key = %q", got)
	}
	harness.choose(t, harness.text(textBanyanAccount))
	if got, ok := harness.model.draft.written()[envBanyanKey]; ok {
		t.Fatalf("back on the subscription the key is still written: %q", got)
	}
}

func TestGatewayOnlyRouteNeedsBothCredentials(t *testing.T) {
	harness := newHarness(t, nil, screenRoute, nil)
	harness.choose(t, string(contracts.PolicyGatewayOnly))
	harness.proceed(t)
	harness.expectScreen(t, screenRoute)
	if !errors.Is(harness.model.notice, errNoGatewayCreds) {
		t.Fatalf("notice = %v, want missing credentials", harness.model.notice)
	}
	harness.fill(t, envGatewayURL, "https://gw.example")
	harness.proceed(t)
	if !errors.Is(harness.model.notice, errIncompleteCreds) {
		t.Fatalf("notice = %v, want incomplete credentials", harness.model.notice)
	}
	harness.fill(t, envGatewayToken, "secret")
	harness.proceed(t)
	harness.expectScreen(t, screenHub)
}

func TestRouteOffersOnlyModelsOfCheckedBackends(t *testing.T) {
	harness := newHarness(t, nil, screenRoute, nil)
	var offered []string
	for _, entry := range harness.model.offeredModels() {
		offered = append(offered, entry.ID)
	}
	if !slices.Equal(offered, []string{"banyan-large"}) {
		t.Fatalf("offered = %v, want only the banyan model", offered)
	}
}

func TestHubSectionReturnsToTheHub(t *testing.T) {
	harness := newHarness(t, nil, screenHub, map[string]string{envHarborToken: "good-token"})
	harness.choose(t, kindHarbor)
	harness.expectScreen(t, screenHarbor)
	harness.proceed(t)
	harness.expectScreen(t, screenHub)
	harness.choose(t, kindHarbor)
	harness.press(tea.KeyMsg{Type: tea.KeyEsc})
	harness.expectScreen(t, screenHub)
}

func TestReviewRowOpensItsSectionAndComesBack(t *testing.T) {
	harness := newHarness(t, nil, screenHarbor, nil)
	harness.fill(t, envHarborUser, "42")
	harness.drive(harness.model.goTo(screenReview))
	harness.choose(t, envHarborUser)
	harness.expectScreen(t, screenHarbor)
	harness.proceed(t)
	harness.expectScreen(t, screenReview)
}

func TestModulesScreenTogglesAndSkipsUncheckedSections(t *testing.T) {
	harness := newHarness(t, nil, screenWelcome, nil)
	harness.choose(t, harness.text(clitext.SetupCustom))
	harness.expectScreen(t, screenModules)
	harness.focus(t, func(row setupRow) bool { return row.text == kindHarbor })
	harness.press(tea.KeyMsg{Type: tea.KeySpace})
	harness.focus(t, func(row setupRow) bool { return row.text == kindConsole })
	harness.press(tea.KeyMsg{Type: tea.KeySpace})
	if harness.model.modules[modHarbor] || !harness.model.modules[modConsole] {
		t.Fatalf("modules = %v, want harbor off and console kept", harness.model.modules)
	}
	harness.proceed(t)
	harness.expectScreen(t, screenBanyan)
}

func TestTheLagoonModuleAsksForItsTokenAndChecksIt(t *testing.T) {
	harness := newHarness(t, nil, screenWelcome, nil)
	harness.choose(t, harness.text(clitext.SetupCustom))
	harness.focus(t, func(row setupRow) bool { return row.text == kindLagoon })
	harness.press(tea.KeyMsg{Type: tea.KeySpace})
	harness.proceed(t)
	harness.expectScreen(t, screenHarbor)
	harness.proceed(t)
	harness.expectScreen(t, screenLagoon)

	harness.fill(t, envLagoonToken, "good-token")
	harness.fill(t, envLagoonUser, "42")
	harness.choose(t, harness.text(textHarborProbe))
	if got := harness.model.probes[modLagoon]; got.state != probePassed || got.params[clitext.ParamName] != "herrscher-bot" {
		t.Fatalf("lagoon probe = %+v, want passed as herrscher-bot", got)
	}
}

const setupManifest = `package main

import (
	// herrscher:plugins
	_ "example.com/banyan"
	_ "example.com/extra-plugin"
	_ "example.com/harbor"
	_ "github.com/Herrscherd/herrscher/plugins/console"
	// herrscher:end
)
`

func TestSourceInstallRewritesPluginsAndRebuilds(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenModules, nil)
	if !slices.Equal(harness.model.extras, []string{"example.com/extra-plugin"}) {
		t.Fatalf("extras = %v, want the unknown module kept", harness.model.extras)
	}
	harness.model.modules[modCedar] = true
	harness.drive(harness.model.goTo(screenInstall))
	if !harness.model.install.done {
		t.Fatalf("install = %+v, want done", harness.model.install)
	}
	data, err := os.ReadFile(filepath.Join(harness.model.deps.hostDir, manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	mods, err := listPlugins(testMessages(), string(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.com/cedar", "example.com/extra-plugin", modConsole} {
		if !slices.Contains(mods, want) {
			t.Errorf("plugins.go = %v, missing %s", mods, want)
		}
	}
	got := harness.shell.goCommands()
	build := "go build -o " + freshBinary(harness.model.deps.binary) + " ."
	if !slices.Contains(got, "go get -- example.com/cedar") || !slices.Contains(got, "go mod tidy") || got[len(got)-1] != build {
		t.Fatalf("commands = %v, want go get, tidy then build", got)
	}
	if binary, err := os.ReadFile(harness.model.deps.binary); err != nil || string(binary) != freshBuild {
		t.Fatalf("binary = %q (%v), want the fresh build in place", binary, err)
	}
	if slices.Contains(got, "go get -- "+modConsole) {
		t.Fatalf("commands = %v, the in-tree module was fetched", got)
	}
}

func TestFailedBuildRestoresPlugins(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenModules, nil)
	harness.shell.replies["go build -o "+freshBinary(harness.model.deps.binary)+" ."] = fakeReply{out: "line one\nboom\n", err: errFixture}
	goMod := filepath.Join(harness.model.deps.hostDir, "go.mod")
	goSum := filepath.Join(harness.model.deps.hostDir, "go.sum")
	if err := os.WriteFile(goMod, []byte("module before\n"), modeFile); err != nil {
		t.Fatal(err)
	}
	harness.shell.effect = func(cmd setupCommand) {
		if cmd.args[0] != verbGet {
			return
		}
		if err := errors.Join(os.WriteFile(goMod, []byte("module after\n"), modeFile), os.WriteFile(goSum, []byte("sum\n"), modeFile)); err != nil {
			t.Error(err)
		}
	}
	harness.model.modules[modCedar] = true
	harness.drive(harness.model.goTo(screenInstall))
	if !errors.Is(harness.model.install.err, errFixture) || !harness.model.install.restored {
		t.Fatalf("install = %+v, want failed and restored", harness.model.install)
	}
	data, err := os.ReadFile(filepath.Join(harness.model.deps.hostDir, manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != setupManifest {
		t.Fatalf("plugins.go = %q, want the original back", data)
	}
	if mod, err := os.ReadFile(goMod); err != nil || string(mod) != "module before\n" {
		t.Fatalf("go.mod = %q (%v), want the original back", mod, err)
	}
	if _, err := os.Stat(goSum); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("go.sum stat err = %v, want it removed since it did not exist", err)
	}
	build := harness.model.install.steps[len(harness.model.install.steps)-2]
	if build.state != probeFailed || build.output != "line one\nboom" {
		t.Fatalf("build step = %+v", build)
	}
	if _, err := os.Stat(harness.model.deps.binary); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("binary stat err = %v, want nothing put in place after a failed build", err)
	}
}

func TestUnchangedStackSkipsTheRebuild(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenReview, nil)
	harness.drive(harness.model.goTo(screenInstall))
	if !harness.model.install.done || len(harness.shell.goCommands()) != 0 {
		t.Fatalf("install = %+v, commands = %v, want done with no go command", harness.model.install, harness.shell.goCommands())
	}
}

func TestDraftForgetsAnEditBackToTheInitialValue(t *testing.T) {
	draft := newDraft(map[string]string{envModel: "a"}, fieldRules(fixtureModules()))
	draft.set(envModel, "b")
	draft.set(fieldCedarKey, "sk")
	if got := draft.written(); len(got) != 1 || got[envModel] != "b" {
		t.Fatalf("written = %v", got)
	}
	draft.set(envModel, "a")
	if got := draft.written(); len(got) != 0 {
		t.Fatalf("written = %v, want nothing", got)
	}
}

func TestSetupEntry(t *testing.T) {
	t.Setenv("HERRSCHER_ENV_FILE", filepath.Join(t.TempDir(), ".env"))
	if screen, err := setupEntry(testMessages(), fixtureModules(), nil); err != nil || screen != screenWelcome {
		t.Fatalf("no env file: screen %s, err %v, want welcome", screen, err)
	}
	if screen, err := setupEntry(testMessages(), fixtureModules(), []string{"route"}); err != nil || screen != screenRoute {
		t.Fatalf("route: screen %s, err %v", screen, err)
	}
	if _, err := setupEntry(testMessages(), fixtureModules(), []string{"nope"}); !errors.Is(err, errUnknownSection) {
		t.Fatalf("unknown section err = %v", err)
	}
	if err := os.WriteFile(os.Getenv("HERRSCHER_ENV_FILE"), nil, modeFile); err != nil {
		t.Fatal(err)
	}
	if screen, err := setupEntry(testMessages(), fixtureModules(), nil); err != nil || screen != screenHub {
		t.Fatalf("with an env file: screen %s, err %v, want the hub", screen, err)
	}
}

func TestViewEscapesCatalogText(t *testing.T) {
	harness := newHarness(t, nil, screenRoute, nil)
	harness.model.route.entries = []modelcatalog.Entry{{ModelSpec: contracts.ModelSpec{ID: "evil\x1b]0;pwn\a", Label: "x"}, Vendor: kindBanyan}}
	view := harness.model.View()
	if strings.Contains(view, "\x1b]0;pwn") || strings.Contains(view, "\a") {
		t.Fatalf("view leaks raw control sequences: %q", view)
	}
	if !strings.Contains(view, "evil") || !strings.Contains(view, "pwn") {
		t.Fatalf("view drops the catalog entry instead of escaping it: %q", view)
	}
}

func TestEveryScreenRenders(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenHub, nil)
	for _, screen := range append(harness.model.flowOrder(), screenWelcome, screenInstall, screenConnections, screenHub) {
		harness.model.screen = screen
		if view := harness.model.View(); !strings.Contains(view, "herrscher · ") {
			t.Errorf("screen %s renders no header", screen)
		}
	}
}

func (harness *setupHarness) startInstallUntilGoGet(t *testing.T) tea.Cmd {
	t.Helper()
	harness.model.modules[modCedar] = true
	cmd := harness.model.goTo(screenInstall)
	for range 2 {
		_, cmd = harness.model.Update(cmd())
	}
	if !harness.model.install.touched {
		t.Fatalf("install = %+v, want plugins.go written before go get", harness.model.install)
	}
	return cmd
}

func (harness *setupHarness) manifestOnDisk(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(harness.model.deps.hostDir, manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCtrlCDuringInstallCancelsRestoresThenQuits(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenReview, nil)
	pending := harness.startInstallUntilGoGet(t)
	if _, cmd := harness.model.Update(tea.KeyMsg{Type: tea.KeyCtrlC}); cmd != nil {
		t.Fatal("ctrl+c quit while a step was still running")
	}
	if harness.model.install.ctx.Err() == nil {
		t.Fatal("ctrl+c left the running step's context alive")
	}
	_, cmd := harness.model.Update(pending())
	if cmd == nil {
		t.Fatal("the aborted install never quits")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("the aborted install returns a command that is not a quit")
	}
	if !errors.Is(harness.model.install.err, errInstallAborted) || !harness.model.install.restored {
		t.Fatalf("install = %+v, want aborted and restored", harness.model.install)
	}
	if got := harness.manifestOnDisk(t); got != setupManifest {
		t.Fatalf("plugins.go = %q, want the original back", got)
	}
}

func TestAbandonedProgramWaitsForTheStepThenRestores(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenReview, nil)
	pending := harness.startInstallUntilGoGet(t)
	entered, release := make(chan struct{}), make(chan struct{})
	harness.shell.effect = func(setupCommand) {
		close(entered)
		<-release
	}
	go pending()
	<-entered
	abandoned := make(chan struct{})
	go func() {
		harness.model.abandon()
		close(abandoned)
	}()
	select {
	case <-abandoned:
		t.Fatal("abandon returned while the step was still running")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-abandoned
	if !errors.Is(harness.model.install.err, errInstallAborted) || !harness.model.install.restored {
		t.Fatalf("install = %+v, want aborted and restored", harness.model.install)
	}
	if got := harness.manifestOnDisk(t); got != setupManifest {
		t.Fatalf("plugins.go = %q, want the original back", got)
	}
}

func TestStaleProbeResultIsDropped(t *testing.T) {
	harness := newHarness(t, nil, screenHarbor, nil)
	harness.fill(t, envHarborToken, "good-token")
	pending := harness.model.runProbe(harness.model.available.at(modHarbor))
	harness.typeText("x")
	harness.model.Update(pending())
	if got, ok := harness.model.probes[modHarbor]; ok {
		t.Fatalf("probe = %+v, want the result for the old token dropped", got)
	}
	harness.drive(harness.model.runProbe(harness.model.available.at(modHarbor)))
	if got := harness.model.probes[modHarbor]; got.state != probeFailed {
		t.Fatalf("probe of the edited token = %+v, want refused", got)
	}
}

func TestWriteSecretsTightensAnOpenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("A=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeSecretsTo(path, map[string]string{envHarborToken: "secret"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != modeSecret {
		t.Fatalf("mode = %v, want %v", info.Mode().Perm(), os.FileMode(modeSecret))
	}
}

func TestWriteSecretsQuotesAValueAndKeepsTheOtherLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stack", ".env")
	if err := writeSecretsTo(path, map[string]string{envHarborToken: "first"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# mine\nexport "+envHarborToken+"=first\nA=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeSecretsTo(path, map[string]string{envHarborToken: "a $value # whole"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# mine\n" + envHarborToken + "='a $value # whole'\nA=1\n"; string(raw) != want {
		t.Fatalf("the file holds %q, want %q", raw, want)
	}
}

func TestWriteSecretsLeavesAFileItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeSecretsTo(path, map[string]string{envHarborToken: "secret"}); err == nil {
		t.Fatal("writeSecretsTo replaced what it could not read")
	}
}

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cases := map[string]string{
		"~":           home,
		"~/vault":     filepath.Join(home, "vault"),
		"~other/x":    "~other/x",
		"/abs/vault":  "/abs/vault",
		"rel/~/vault": "rel/~/vault",
	}
	for in, want := range cases {
		if got := expandHome(in); got != want {
			t.Errorf("expandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVaultPlaceholderPathIsAccepted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, ".herrscher"), modeDirPrivate); err != nil {
		t.Fatal(err)
	}
	harness := newHarness(t, nil, screenLedger, nil)
	harness.fill(t, envLedgerDir, ledgerPlaceholder)
	harness.drive(harness.model.runProbe(harness.model.available.at(modLedger)))
	if got := harness.model.probes[modLedger]; got.key != textLedgerOK {
		t.Fatalf("probe = %+v, want the placeholder path accepted", got)
	}
	if got := harness.model.draft.written()[envLedgerDir]; got != filepath.Join(home, ".ledger") {
		t.Fatalf("written vault = %q, want the home expanded", got)
	}
}

func TestSecretMaskHidesTheLength(t *testing.T) {
	harness := newHarness(t, nil, screenReview, nil)
	short, long := harness.model.shownValue(envHarborToken, "ab"), harness.model.shownValue(envHarborToken, strings.Repeat("z", 60))
	if short != long {
		t.Fatalf("masks differ: %q vs %q", short, long)
	}
}

func TestAbandonBeforeTheStepRunsSkipsIt(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenReview, nil)
	pending := harness.startInstallUntilGoGet(t)
	harness.model.abandon()
	if !harness.model.install.restored {
		t.Fatalf("install = %+v, want restored", harness.model.install)
	}
	if done, ok := pending().(stepDoneMsg); !ok || !errors.Is(done.err, errInstallAborted) {
		t.Fatal("a step dispatched after abandon still ran")
	}
	if slices.ContainsFunc(harness.shell.commands(), func(line string) bool { return strings.HasPrefix(line, "go get") }) {
		t.Fatalf("commands = %v, want go get never run", harness.shell.commands())
	}
}

func TestCtrlCShowsTheInstallIsStopping(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenReview, nil)
	harness.startInstallUntilGoGet(t)
	harness.model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if view := harness.model.View(); !strings.Contains(view, harness.text(clitext.SetupInstallStopping)) {
		t.Fatalf("view after ctrl+c = %q, want the stopping notice", view)
	}
}

func TestExecRunnerKeepsASuccessWhoseChildHoldsTheOutput(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	out, err := execRunner(t.Context(), setupCommand{name: "sh", args: []string{"-c", "sleep 7 & echo ok"}})
	if err != nil || string(out) != "ok\n" {
		t.Fatalf("out %q, err %v, want ok and no error", out, err)
	}
}

func TestExecRunnerReportsAFailure(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	if _, err := execRunner(t.Context(), setupCommand{name: "sh", args: []string{"-c", "exit 3"}}); err == nil {
		t.Fatal("a failing command reported success")
	}
}

func TestStepGateLeavesOnce(t *testing.T) {
	gate := newStepGate()
	if !gate.enter() {
		t.Fatal("a fresh gate refused entry")
	}
	gate.leave()
	gate.leave()
	if busy := gate.close(); busy == nil {
		t.Fatal("an entered gate gave nothing to wait on")
	}
	if gate.enter() {
		t.Fatal("a closed gate let a step in")
	}
}

func TestAbandonGivesUpOnAStuckStepAndLeavesTheFiles(t *testing.T) {
	harness := newHarness(t, []byte(setupManifest), screenReview, nil)
	harness.model.deps.abandonWait = 20 * time.Millisecond
	pending := harness.startInstallUntilGoGet(t)
	entered, release := make(chan struct{}), make(chan struct{})
	harness.shell.effect = func(setupCommand) {
		close(entered)
		<-release
	}
	finished := make(chan struct{})
	go func() {
		pending()
		close(finished)
	}()
	<-entered
	harness.model.abandon()
	if !errors.Is(harness.model.install.cleanupErr, errStepStillRuns) || harness.model.install.restored {
		t.Fatalf("install = %+v, want gave up without restoring", harness.model.install)
	}
	if got := harness.manifestOnDisk(t); got == setupManifest {
		t.Fatal("plugins.go was put back while the step still ran")
	}
	close(release)
	<-finished
}

func TestAKeyInTheSettingsPicksItsBackend(t *testing.T) {
	harness := newHarness(t, nil, screenWelcome, map[string]string{envPineKey: "good-key"})
	if !harness.model.modules[modPine] || harness.model.modes[modPine] != 1 {
		t.Fatalf("modules = %v, mode = %d; want the backend on its key", harness.model.modules, harness.model.modes[modPine])
	}
}
