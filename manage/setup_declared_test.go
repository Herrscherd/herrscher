package manage

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func (harness *setupHarness) state(t *testing.T, kind string) hubSection {
	t.Helper()
	for _, section := range harness.model.sections() {
		if section.name == kind {
			return section
		}
	}
	t.Fatalf("the dashboard shows no %s", kind)
	return hubSection{}
}

func TestACheckReceivesOnlyTheFieldsItReads(t *testing.T) {
	harness := newHarness(t, nil, screenHarbor, map[string]string{envHarborToken: "good-token", envHarborUser: "42"})
	request := harness.model.probeRequest(harness.model.available.at(modHarbor))
	if len(request.values) != 1 || request.values["token"] != "good-token" {
		t.Fatalf("values = %v, want the token alone", request.values)
	}
}

func TestACheckNeverShowsASecretItWasLent(t *testing.T) {
	for _, secret := range []string{"123:secret", "123:sec ret", " 123:secret "} {
		leak := secret + " " + strings.TrimSpace(secret) + " " + url.PathEscape(secret) + " " + url.QueryEscape(secret)
		for name, result := range map[string]contracts.SetupResult{
			"error":   {Err: errors.New("get /bot" + leak)},
			"account": {State: contracts.SetupSignedIn, Name: leak},
			"passed":  {State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: textHarborOK, Params: map[string]any{"Name": leak}}},
			"failed":  {Message: contracts.SetupMessage{Key: textHarborOK, Params: map[string]any{"Name": leak}}},
		} {
			request := probeRequest{secrets: []string{secret}, check: func(context.Context, contracts.SetupProbe) contracts.SetupResult { return result }}
			got := setupProber{}.ask(t.Context(), request)
			shown := msg(testMessages(), got.key, got.params)
			if strings.Contains(shown, "secret") || strings.Contains(shown, "sec ret") || strings.Contains(shown, "sec%20ret") || strings.Contains(shown, "sec+ret") {
				t.Errorf("%s of %q shows %q", name, secret, shown)
			}
		}
	}
}

func TestASecretFieldIsMaskedAndKeptOutOfAFailedCheck(t *testing.T) {
	harness := newHarness(t, nil, screenHarbor, nil)
	harness.fill(t, envHarborToken, unreachableToken)
	harness.choose(t, harness.text(textHarborProbe))
	if got := harness.model.probes[modHarbor]; got.key != clitext.SetupProbeFailed {
		t.Fatalf("probe = %+v, want the check failed", got)
	}
	screen := harness.model.View()
	harness.drive(harness.model.goTo(screenReview))
	for name, view := range map[string]string{"screen": screen, "review": harness.model.View()} {
		if strings.Contains(view, unreachableToken) || !strings.Contains(view, "•") {
			t.Errorf("%s shows the token or no mask: %q", name, view)
		}
	}
}

func TestACheckThatIgnoresItsDeadlineIsAbandoned(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		request := probeRequest{check: func(context.Context, contracts.SetupProbe) contracts.SetupResult {
			<-release
			return contracts.SetupResult{State: contracts.SetupKeyAccepted}
		}}
		started := time.Now()
		got := setupProber{}.ask(t.Context(), request)
		if got.state != probeFailed || got.cause == nil || got.cause.Error() != context.DeadlineExceeded.Error() || time.Since(started) != probeTimeout {
			t.Fatalf("after %s, probe = %+v, want it given up on after %s", time.Since(started), got, probeTimeout)
		}
		close(release)
	})
}

func TestEveryOutcomeOfACheckHasItsText(t *testing.T) {
	cases := []struct {
		result contracts.SetupResult
		key    clitext.Key
		passed bool
	}{
		{contracts.SetupResult{State: contracts.SetupSignedIn, Name: "ana"}, clitext.SetupLoggedIn, true},
		{contracts.SetupResult{State: contracts.SetupSignedOut}, clitext.SetupLoggedOut, false},
		{contracts.SetupResult{State: contracts.SetupKeyEmpty}, clitext.SetupKeyEmpty, false},
		{contracts.SetupResult{State: contracts.SetupKeyAccepted}, clitext.SetupKeyAccepted, true},
		{contracts.SetupResult{State: contracts.SetupKeyRefused}, clitext.SetupKeyRefused, false},
		{contracts.SetupResult{State: contracts.SetupCommandMissing, Name: "elm"}, clitext.SetupCLIMissing, false},
		{contracts.SetupResult{State: contracts.SetupPassed, Err: errFixture}, clitext.SetupProbeFailed, false},
		{contracts.SetupResult{}, clitext.SetupProbeFailed, false},
		{contracts.SetupResult{State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: textLedgerOK}}, textLedgerOK, true},
		{contracts.SetupResult{Message: contracts.SetupMessage{Key: textHarborRefused}}, textHarborRefused, false},
	}
	for _, tc := range cases {
		got := probeRequest{}.result(tc.result)
		if got.key != tc.key || (got.state == probePassed) != tc.passed {
			t.Errorf("%+v gives %+v, want %s, passed %v", tc.result, got, tc.key, tc.passed)
		}
		if text := msg(testMessages(), got.key, got.params); text == string(got.key) {
			t.Errorf("%+v renders no text", tc.result)
		}
	}
	if got := (probeRequest{loginExpected: true}).result(contracts.SetupResult{State: contracts.SetupSignedOut}); got.key != clitext.SetupLoginUnfinished {
		t.Errorf("signed out after a login gives %+v, want the login unfinished", got)
	}
}

func TestACheckRunsItsCommandsWithoutTheVariablesItsPluginDrops(t *testing.T) {
	harness := newHarness(t, nil, screenPine, nil)
	harness.model.modules[modPine] = true
	harness.drive(harness.model.statusCheck(harness.model.available.at(modPine)))
	call := harness.shell.call(t, "pine status")
	if !slices.Equal(call.unset, []string{"PINE_KEY", "PINE_OTHER_KEY"}) {
		t.Fatalf("unset = %v, want the variables the plugin declares", call.unset)
	}
	t.Setenv("PINE_KEY", "key-of-the-shell")
	out, err := execRunner(t.Context(), setupCommand{name: "sh", args: []string{"-c", "env"}, unset: call.unset})
	if err != nil || strings.Contains(string(out), "PINE_KEY") {
		t.Fatalf("the command inherits a dropped variable (%v):\n%s", err, out)
	}
}

func TestAKeyNobodySavesIsLentToTheCheckAlone(t *testing.T) {
	harness := newHarness(t, nil, screenCedar, nil)
	harness.choose(t, harness.text(clitext.SetupAPIKey))
	harness.fill(t, fieldCedarKey, "secret-key")
	harness.choose(t, harness.text(clitext.SetupCheckKey))
	if got := harness.model.probes[modCedar]; got.state != probePassed {
		t.Fatalf("probe = %+v, want signed in", got)
	}
	if login := harness.shell.call(t, "cedar login --with-key"); login.stdin != "secret-key" {
		t.Fatalf("stdin = %q, want the key", login.stdin)
	}
	if written := harness.model.draft.written(); len(written) != 0 {
		t.Fatalf("written = %v, want the key kept out of the settings", written)
	}
	harness.model.modules[modCedar] = true
	harness.drive(harness.model.goTo(screenReview))
	if text := rowsText(harness.model); strings.Contains(text, "secret-key") {
		t.Fatalf("the review shows the key: %q", text)
	}
}

func TestAnInvalidSettingTurnsTheSectionRed(t *testing.T) {
	for env, bad := range map[string]bool{"": true, "ana": true, "42": false} {
		harness := newHarness(t, nil, screenHub, map[string]string{envLagoonToken: "good-token", "LAGOON_USERS": env})
		harness.model.modules[modLagoon] = true
		section := harness.state(t, kindLagoon)
		if flagged := section.tone == toneBad && section.state == harness.text(textLagoonBad); flagged != bad {
			t.Errorf("users %q: section = %+v, want flagged %v", env, section, bad)
		}
	}
}

func TestTheDashboardTellsWhatEachModuleLacks(t *testing.T) {
	harness := newHarness(t, nil, screenHub, nil)
	harness.model.modules[modCypress] = true
	for kind, want := range map[string]string{
		kindHarbor:  harness.text(clitext.SetupHubMissing),
		kindCypress: harness.text(clitext.SetupHubMissing),
		kindLagoon:  harness.text(clitext.SetupHubUnchecked),
		kindLedger:  ledgerPlaceholder,
		kindBanyan:  harness.model.text(clitext.SetupLoggedIn, clitext.Params{clitext.ParamName: "max"}),
	} {
		if section := harness.state(t, kind); section.state != want {
			t.Errorf("%s = %q, want %q", kind, section.state, want)
		}
	}
}

func TestOnlyBackgroundChecksRunUnattended(t *testing.T) {
	harness := newHarness(t, nil, screenRoute, map[string]string{envHarborToken: "good-token", envLedgerDir: "/ledger"})
	for _, mod := range harness.model.available {
		harness.model.modules[mod.Path] = true
	}
	harness.model.probeQuietly(t.Context())
	var checked []string
	for path := range harness.model.probes {
		checked = append(checked, path)
	}
	slices.Sort(checked)
	if !slices.Equal(checked, []string{modBanyan, modHarbor}) {
		t.Fatalf("checked = %v, want the background checks whose settings are filled in", checked)
	}
}

func TestRouteOffersTheModelsOfEachChosenBackend(t *testing.T) {
	harness := newHarness(t, nil, screenRoute, nil)
	harness.model.modules = moduleSet{modPine: true}
	if offered := harness.model.offeredModels(); len(offered) != 1 || offered[0].ID != "pine-build" {
		t.Fatalf("offered = %+v, want the model of the chosen backend", offered)
	}
}

const listedModules = `[
	{"module": "example.com/elm", "category": "backend", "kind": "elm", "order": 9},
	{"module": "example.com/banyan", "category": "backend", "kind": "banyan", "order": 0}
]`

func TestAModuleThisBinaryLacksIsOfferedButNotConfigured(t *testing.T) {
	modules, err := joinModules(fixturePlugins(), []byte(listedModules))
	if err != nil {
		t.Fatal(err)
	}
	if mod := modules.find(catBackend, "elm"); mod == nil || mod.compiledIn() || mod.screen() != nil {
		t.Fatalf("module = %+v, want it offered without a screen", mod)
	}
	if got := len(modules.in(catBackend)); got != len(fixtureModules().in(catBackend))+1 {
		t.Fatalf("%d backends, want the compiled in one listed once", got)
	}
	paths, err := resolveStack(testMessages(), modules, map[string]string{catBackend: "elm"}, nil)
	if err != nil || !slices.Contains(paths, "example.com/elm") {
		t.Fatalf("stack = %v (%v), want the module composed", paths, err)
	}
	harness := newHarness(t, []byte(setupManifest), screenModules, nil)
	harness.model.available = modules
	text := rowsText(harness.model)
	if !strings.Contains(text, "example.com/elm") {
		t.Fatalf("modules = %q, want the module named by its path", text)
	}
	harness.model.modules["example.com/elm"] = true
	if view := harness.model.View(); !strings.Contains(view, harness.text(clitext.SetupModuleLater)) {
		t.Fatalf("view = %q, want the module marked as not here yet", view)
	}
	if got := modules.trials(moduleSet{"example.com/elm": true}, noSetting); len(got) != 0 {
		t.Fatalf("trials = %+v, want none", got)
	}
}

func TestABinaryHostOffersOnlyTheModulesItHolds(t *testing.T) {
	modules, err := joinModules(fixturePlugins(), []byte(listedModules))
	if err != nil {
		t.Fatal(err)
	}
	model := newSetupModel(testMessages(), setupDeps{modules: modules}, setupStart{ctx: t.Context(), getenv: noSetting, screen: screenModules})
	if model.available.find(catBackend, "elm") != nil {
		t.Fatal("a binary host offers a module it cannot install")
	}
}

func TestModulesAreListedByCategoryThenOrder(t *testing.T) {
	var kinds []string
	for _, mod := range fixtureModules() {
		kinds = append(kinds, mod.Kind)
	}
	if want := []string{kindConsole, kindHarbor, kindLagoon, kindBanyan, kindCedar, kindCypress, kindPine, kindAcacia, kindLedger}; !slices.Equal(kinds, want) {
		t.Fatalf("modules = %v, want %v", kinds, want)
	}
}

func TestAModuleOfASingleChoiceCategoryIsExclusive(t *testing.T) {
	group := setupCategory{category: catMemory}
	members := setupModules{{Path: "one"}, {Path: "two"}}
	set := moduleSet{"one": true}
	set.toggle(group, members, members[1])
	if set["one"] || !set["two"] {
		t.Fatalf("set = %v, want the second alone", set)
	}
	builtIn := fixtureModules().at(modConsole)
	set[modConsole] = true
	set.toggle(setupCategory{multi: true}, setupModules{builtIn}, builtIn)
	if !set[modConsole] {
		t.Fatal("the built in module toggled")
	}
}

func TestHostPluginsRoundTripUnchanged(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", manifestFile))
	if err != nil {
		t.Fatal(err)
	}
	paths, err := listPlugins(testMessages(), string(source))
	if err != nil {
		t.Fatal(err)
	}
	installable, err := joinModules(nil, installableModules)
	if err != nil {
		t.Fatal(err)
	}
	set, extras := installable.chosenFrom(paths)
	rendered, err := setPlugins(testMessages(), string(source), set.paths(extras))
	if err != nil {
		t.Fatal(err)
	}
	if rendered != string(source) {
		t.Fatal("reading then writing the host plugins.go changes it")
	}
}

func TestASetupTheHostCannotShowIsRefusedAtStartup(t *testing.T) {
	plugin := func(kind string) contracts.Plugin {
		return contracts.Plugin{
			Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryGateway},
			Catalog:  fixtureCatalog(),
			Setup:    &contracts.SetupDeclaration{Module: "example.com/" + kind, About: "fixture.about"},
		}
	}
	writing := func(kind, env string) contracts.Plugin {
		written := plugin(kind)
		written.Setup.Screen = &contracts.SetupScreen{Modes: []contracts.SetupMode{{Fields: []contracts.SetupField{{Key: "token", Env: env, Label: "fixture.token"}}}}}
		return written
	}
	reader := contracts.Plugin{Manifest: contracts.Manifest{Kind: "ash", Config: []contracts.Setting{{Key: "token", Env: "ASH_TOKEN"}}}}
	sameModule := plugin("ash")
	sameModule.Setup.Module = "example.com/elm"
	broken := plugin("elm")
	broken.Setup.About = "cli.setup.title"
	cases := map[string]struct {
		plugins []contracts.Plugin
		want    error
	}{
		"valid":              {[]contracts.Plugin{plugin("elm"), plugin("ash"), {}}, nil},
		"host section":       {[]contracts.Plugin{plugin("route")}, ErrSetupName},
		"check verb":         {[]contracts.Plugin{plugin("check")}, ErrSetupName},
		"same name":          {[]contracts.Plugin{plugin("elm"), plugin("elm")}, ErrSetupName},
		"same module":        {[]contracts.Plugin{plugin("elm"), sameModule}, ErrSetupModuleTaken},
		"host variable":      {[]contracts.Plugin{writing("elm", envGatewayToken)}, ErrSetupHostVariable},
		"lower case host":    {[]contracts.Plugin{writing("elm", "herrscher_model")}, ErrSetupHostVariable},
		"system variable":    {[]contracts.Plugin{writing("elm", "PATH")}, ErrSetupSystemVariable},
		"system family":      {[]contracts.Plugin{writing("elm", "LD_PRELOAD")}, ErrSetupSystemVariable},
		"own variables":      {[]contracts.Plugin{writing("elm", "ELM_TOKEN"), writing("ash", "ASH_TOKEN")}, nil},
		"written twice":      {[]contracts.Plugin{writing("elm", "ASH_TOKEN"), writing("ash", "ASH_TOKEN")}, ErrSetupVariableTaken},
		"read by another":    {[]contracts.Plugin{writing("elm", "ASH_TOKEN"), reader}, ErrSetupVariableTaken},
		"text of the host":   {[]contracts.Plugin{broken}, contracts.ErrSetupText},
		"kind that is empty": {[]contracts.Plugin{plugin("")}, ErrSetupName},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := ValidateSetups(tc.plugins); !errors.Is(err, tc.want) {
				t.Fatalf("ValidateSetups = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestACompiledPluginHidesItsInstallableEntry(t *testing.T) {
	plugins := []contracts.Plugin{{
		Manifest: contracts.Manifest{Kind: "elm", Category: contracts.CategoryGateway},
		Setup:    &contracts.SetupDeclaration{Module: "example.com/elm"},
	}}
	installable := `[
		{"module":"example.com/elm","category":"gateway","kind":"renamed"},
		{"module":"example.com/fork","category":"gateway","kind":"elm"},
		{"module":"example.com/ash","category":"gateway","kind":"ash"}
	]`
	modules, err := joinModules(plugins, []byte(installable))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, mod := range modules {
		paths = append(paths, mod.Path)
	}
	if want := []string{"example.com/ash", "example.com/elm"}; !slices.Equal(paths, want) {
		t.Fatalf("modules = %v, want %v", paths, want)
	}
}
