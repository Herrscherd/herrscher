package host

import (
	"context"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/skills"
)

func creds(t *testing.T) contracts.GatewayCreds {
	t.Helper()
	c, err := contracts.NewGatewayCreds("https://gw.neublox.xyz", "tok-123")
	if err != nil {
		t.Fatalf("NewGatewayCreds: %v", err)
	}
	return c
}

func TestGatewayEnvBanyanSetsBothHalves(t *testing.T) {
	env := gatewayEnvFor(backendfixture.Kind, creds(t), "glm-4.7")
	if env["TESTBACKEND_BASE_URL"] != "https://gw.neublox.xyz" {
		t.Errorf("TESTBACKEND_BASE_URL = %q", env["TESTBACKEND_BASE_URL"])
	}
	if env["TESTBACKEND_API_KEY"] != "tok-123" {
		t.Errorf("TESTBACKEND_API_KEY = %q", env["TESTBACKEND_API_KEY"])
	}
}

func TestGatewayEnvSetsAPIKeyAndNeverBothVariables(t *testing.T) {
	env := gatewayEnvFor(backendfixture.Kind, creds(t), "banyan-opal-5")

	if strings.TrimSpace(env["TESTBACKEND_API_KEY"]) == "" {
		t.Error("TESTBACKEND_API_KEY doit être posé avec une valeur non vide")
	}
	if _, hasOld := env["ARBOR_AUTH_TOKEN"]; hasOld {
		t.Error("ARBOR_AUTH_TOKEN ne doit plus être posé : les deux ensemble donnent un 401")
	}
}

func TestGatewayEnvNeverHalfSet(t *testing.T) {
	for _, vendor := range []string{backendfixture.Kind, backendfixture.Kind} {
		gateway, ok := declaration.Gateway(vendor)
		if !ok {
			t.Fatalf("%s declares no gateway", vendor)
		}
		env := gatewayEnvFor(vendor, creds(t), "m")
		for k, v := range env {
			if v == "" {
				t.Errorf("%s: %q is set to the empty string", vendor, k)
			}
		}
		if env[gateway.BaseURLEnv] == "" || env[gateway.TokenEnv] == "" {
			t.Errorf("%s: gateway env %+v, want both the URL and the token", vendor, env)
		}
	}
}

func TestGatewayEnvUnknownVendorIsEmpty(t *testing.T) {
	if env := gatewayEnvFor("thirdkind", creds(t), "m"); len(env) != 0 {
		t.Fatalf("gatewayEnvFor(cursor) = %+v, want empty", env)
	}
}

func resetGatewayCapture(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		capturedGateway.mu.Lock()
		capturedGateway.url, capturedGateway.token, capturedGateway.captured = "", "", false
		capturedGateway.mu.Unlock()
	})
}

func TestCaptureGatewayCredsRemovesThePairFromTheEnvironment(t *testing.T) {
	resetGatewayCapture(t)
	env := map[string]string{EnvGatewayURL: "https://gw", EnvGatewayToken: "tok"}
	unset := []string{}
	captureGatewayCreds(
		func(k string) string { return env[k] },
		func(k string) error { unset = append(unset, k); delete(env, k); return nil },
	)
	for _, k := range []string{EnvGatewayURL, EnvGatewayToken} {
		if _, still := env[k]; still {
			t.Errorf("%s survived the capture: it would propagate to every child", k)
		}
	}
	if len(unset) != 2 {
		t.Errorf("unset %v, want both variables", unset)
	}
	creds, err := loadGatewayCreds(func(string) string { return "" })
	if err != nil {
		t.Fatalf("loadGatewayCreds after capture: %v", err)
	}
	if creds.BaseURL() != "https://gw" || creds.Token() != "tok" {
		t.Fatalf("captured creds = %q %q", creds.BaseURL(), creds.Token())
	}
}

func TestGatewayEnvPairsCarriesTheCapturedPair(t *testing.T) {
	resetGatewayCapture(t)
	env := map[string]string{EnvGatewayURL: "https://gw", EnvGatewayToken: "tok"}
	captureGatewayCreds(func(k string) string { return env[k] }, func(k string) error { delete(env, k); return nil })

	got := GatewayEnvPairs()
	want := []string{EnvGatewayURL + "=https://gw", EnvGatewayToken + "=tok"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("GatewayEnvPairs() = %v, want %v", got, want)
	}
}

func TestGatewayEnvPairsEmptyWithoutCredentials(t *testing.T) {
	resetGatewayCapture(t)
	captureGatewayCreds(func(string) string { return "" }, func(string) error { return nil })
	if got := GatewayEnvPairs(); len(got) != 0 {
		t.Fatalf("GatewayEnvPairs() = %v, want empty", got)
	}
}

func TestNativeSpawnEnvironmentCarriesNoGatewayVariables(t *testing.T) {
	resetGatewayCapture(t)
	t.Setenv(EnvGatewayURL, "https://gw")
	t.Setenv(EnvGatewayToken, "tok")
	CaptureGatewayCreds()

	spawnEnv, err := spawnEnvFor(clitext.NewMessages(), modelcatalog.Entry{
		Vendor:    backendfixture.Kind,
		ModelSpec: contracts.ModelSpec{ID: "m", Label: "M", Arg: "m", Route: contracts.RouteNative},
	}, os.Getenv)
	if err != nil {
		t.Fatalf("spawnEnvFor(clitext.NewMessages(), native): %v", err)
	}
	for _, kv := range contracts.MergeEnv(os.Environ(), spawnEnv) {
		if strings.HasPrefix(kv, EnvGatewayURL+"=") || strings.HasPrefix(kv, EnvGatewayToken+"=") {
			t.Fatalf("a native-route child would be spawned with %q: the product credential leaks to the vendor CLI", kv)
		}
	}
}

func TestLoadGatewayCredsRefusesHalfConfig(t *testing.T) {
	resetGatewayCapture(t)
	half := func(k string) string {
		if k == "NEUBLOX_GATEWAY_URL" {
			return "https://gw"
		}
		return ""
	}
	if _, err := loadGatewayCreds(half); err == nil {
		t.Fatal("loadGatewayCreds accepted a URL with no token")
	}
}

func TestLoadGatewayCredsAcceptsFullConfig(t *testing.T) {
	resetGatewayCapture(t)
	full := func(k string) string {
		switch k {
		case "NEUBLOX_GATEWAY_URL":
			return "https://gw"
		case "NEUBLOX_GATEWAY_TOKEN":
			return "tok"
		}
		return ""
	}
	c, err := loadGatewayCreds(full)
	if err != nil {
		t.Fatalf("loadGatewayCreds: %v", err)
	}
	if c.BaseURL() != "https://gw" || c.Token() != "tok" {
		t.Fatalf("loadGatewayCreds = %q %q", c.BaseURL(), c.Token())
	}
}

func TestBackendRequestNativeInjectsNothing(t *testing.T) {
	env, err := spawnEnvFor(clitext.NewMessages(), modelcatalog.Entry{
		Vendor:    backendfixture.Kind,
		ModelSpec: contracts.ModelSpec{ID: "m", Label: "M", Arg: "m", Route: contracts.RouteNative},
	}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("spawnEnvFor(clitext.NewMessages(), native): %v", err)
	}
	if len(env) != 0 {
		t.Fatalf("native route produced env %+v, want empty", env)
	}
}

func TestBackendRequestGatewayWithoutCredsFails(t *testing.T) {
	_, err := spawnEnvFor(clitext.NewMessages(), modelcatalog.Entry{
		Vendor:    backendfixture.Kind,
		ModelSpec: contracts.ModelSpec{ID: "g", Label: "G", Arg: "g", Route: contracts.RouteGateway},
	}, func(string) string { return "" })
	if err == nil {
		t.Fatal("spawnEnvFor(clitext.NewMessages(), gateway) succeeded with no credentials. It must fail closed")
	}
}

func TestBuildBackendForRejectsUnknownModel(t *testing.T) {
	_, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, ModelID: "no-such-model",
	})
	if err == nil {
		t.Fatal("BuildBackendFor accepted an unknown model ID")
	}
	if !strings.Contains(err.Error(), "no-such-model") {
		t.Fatalf("error does not name the model: %v", err)
	}
}

func TestBuildBackendForRefusesAModellessSpawnUnderGatewayOnly(t *testing.T) {
	t.Setenv("HERRSCHER_ROUTE_POLICY", "gateway-only")
	_, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind})
	if err == nil {
		t.Fatal("BuildBackendFor spawned with no model under gateway-only. It would run on the local login")
	}
	if !strings.Contains(err.Error(), "gateway-only") {
		t.Fatalf("error does not name the policy that refused it: %v", err)
	}
}

func TestBuildBackendForWithoutModelIDKeepsCmdPath(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: backendfixture.Kind, Category: contracts.CategoryBackend},
		Backend: func(context.Context, contracts.PluginConfig) (contracts.Backend, error) {
			return seedBackend{}, nil
		},
	})

	if _, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, Kind: "oneshot",
	}); err != nil {
		t.Fatalf("cmd path (no ModelID) failed: %v", err)
	}
}

func gatewayPlugin(t *testing.T, gotCfg *contracts.PluginConfig) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareWith(&contracts.Default, []contracts.ModelSpec{{
		ID: "gw-opal", Label: "GW Opal", Arg: "opal", Route: contracts.RouteGateway,
	}}, func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
		*gotCfg = cfg
		return seedBackend{}, nil
	})
	t.Setenv("NEUBLOX_GATEWAY_URL", "https://gw.neublox.xyz")
	t.Setenv("NEUBLOX_GATEWAY_TOKEN", "tok-123")
}

func TestBuildBackendForInjectsResolvedGatewayEnv(t *testing.T) {
	var cfg contracts.PluginConfig
	gatewayPlugin(t, &cfg)

	if _, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Cmd: backendfixture.Kind, ModelID: "gw-opal", Models: listedModels(t, contracts.Default.Backends()),
	}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	raw, ok := cfg.Settings["env"]
	if !ok {
		t.Fatal(`no "env" setting handed to the plugin: the gateway credentials never reached the backend`)
	}
	env := contracts.ParseEnvSetting(raw)
	if env["TESTBACKEND_BASE_URL"] != "https://gw.neublox.xyz" {
		t.Errorf("TESTBACKEND_BASE_URL = %q", env["TESTBACKEND_BASE_URL"])
	}
	if env["TESTBACKEND_API_KEY"] != "tok-123" {
		t.Errorf("TESTBACKEND_API_KEY = %q", env["TESTBACKEND_API_KEY"])
	}
	if env[backendfixture.ModelEnv] != "opal" {
		t.Errorf("%s = %q", backendfixture.ModelEnv, env[backendfixture.ModelEnv])
	}
}

func nativePlugin(t *testing.T, gotCfg *contracts.PluginConfig) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.DeclareWith(&contracts.Default, []contracts.ModelSpec{{
		ID: "native-opal", Label: "Opal", Arg: "opal", Route: contracts.RouteNative,
	}}, func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
		*gotCfg = cfg
		return seedBackend{}, nil
	})
}

func TestBuildBackendForSetsModelSettingOnNativeRoute(t *testing.T) {
	var cfg contracts.PluginConfig
	nativePlugin(t, &cfg)

	if _, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Cmd: backendfixture.Kind, ModelID: "native-opal", Models: listedModels(t, contracts.Default.Backends()),
	}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if got := cfg.Settings["model"]; got != "opal" {
		t.Fatalf(`cfg.Settings["model"] = %q, want "opal": the resolved model never reached the backend`, got)
	}
}

func TestBuildBackendForSetsModelSettingOnGatewayRoute(t *testing.T) {
	var cfg contracts.PluginConfig
	gatewayPlugin(t, &cfg)

	if _, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Cmd: backendfixture.Kind, ModelID: "gw-opal", Models: listedModels(t, contracts.Default.Backends()),
	}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if got := cfg.Settings["model"]; got != "opal" {
		t.Fatalf(`cfg.Settings["model"] = %q, want "opal"`, got)
	}
}

func TestBuildBackendForRejectsVendorModelMismatch(t *testing.T) {
	var cfg contracts.PluginConfig
	gatewayPlugin(t, &cfg)
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "otherkind", Category: contracts.CategoryBackend},
		Backend: func(_ context.Context, c contracts.PluginConfig) (contracts.Backend, error) {
			cfg = c
			return seedBackend{}, nil
		},
	})

	_, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Vendor: "otherkind", Cmd: "otherkind", ModelID: "gw-opal", Models: listedModels(t, contracts.Default.Backends()),
	})
	if err == nil {
		t.Fatal("a cedar spawn carrying a banyan model was accepted; it would run on the machine's own login")
	}
	if !strings.Contains(err.Error(), "otherkind") || !strings.Contains(err.Error(), "gw-opal") {
		t.Fatalf("error names neither the vendor nor the model: %v", err)
	}
}

func TestBuildBackendForAcceptsMatchingVendor(t *testing.T) {
	var cfg contracts.PluginConfig
	nativePlugin(t, &cfg)
	if _, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, ModelID: "native-opal", Models: listedModels(t, contracts.Default.Backends()),
	}); err != nil {
		t.Fatalf("matching vendor+model rejected: %v", err)
	}
}

type fakeRemoteResolver struct{ called bool }

func (f *fakeRemoteResolver) Backend(context.Context, []contracts.Plugin, ...string) (contracts.Backend, bool, error) {
	f.called = true
	return seedBackend{}, true, nil
}

func TestBuildBackendForRefusesGatewayModelWithRemoteBackend(t *testing.T) {
	var cfg contracts.PluginConfig
	gatewayPlugin(t, &cfg)
	fake := &fakeRemoteResolver{}

	_, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{Cmd: backendfixture.Kind, ModelID: "gw-opal", Models: listedModels(t, contracts.Default.Backends()), resolver: fake})
	if err == nil {
		t.Fatal("a gateway model resolved through the remote backend resolver must be refused, not silently stripped of its credentials")
	}
	if !strings.Contains(err.Error(), "gw-opal") {
		t.Fatalf("error does not name the model: %v", err)
	}
	if !fake.called {
		t.Fatal("the remote resolver seam was never consulted; the test proves nothing")
	}
}

func TestBuildBackendForKeepsRemoteBackendWithoutModel(t *testing.T) {
	be, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, resolver: &fakeRemoteResolver{}})
	if err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	if be == nil {
		t.Fatal("remote backend not returned")
	}
}

func TestBuildBackendForRefusesAccountWithRemoteBackend(t *testing.T) {
	fake := &fakeRemoteResolver{}

	_, err := BuildBackendFor(context.Background(), clitext.NewMessages(), BackendRequest{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, Account: "perso", resolver: fake})
	if err == nil {
		t.Fatal("an account on a remote backend must be refused, not silently ignored")
	}
	if !strings.Contains(err.Error(), "perso") {
		t.Fatalf("error does not name the account: %v", err)
	}
	if !fake.called {
		t.Fatal("the remote resolver seam was never consulted; the test proves nothing")
	}
}

func TestChooseVendorDerivesTheVendorFromTheModel(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")

	vendor, entry, err := chooseVendor("", "", "b-native", fakePlugins(), listedModels(t, fakePlugins()))
	if err != nil {
		t.Fatalf("chooseVendor: %v", err)
	}
	if vendor != "beta" {
		t.Fatalf("vendor %q, want beta, the owner of model b-native", vendor)
	}
	if entry.ID != "b-native" {
		t.Fatalf("entry %q, want b-native", entry.ID)
	}
	if _, _, err := chooseVendor("alpha", "", "b-native", fakePlugins(), listedModels(t, fakePlugins())); err == nil {
		t.Fatal("a model requested on a vendor that does not own it must be refused")
	}
}

func TestChooseVendorReadsTheBackendEnvironment(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "beta")

	vendor, _, err := chooseVendor("", "", "", fakePlugins(), listedModels(t, fakePlugins()))
	if err != nil {
		t.Fatalf("chooseVendor: %v", err)
	}
	if vendor != "beta" {
		t.Fatalf("vendor %q, want beta from HERRSCHER_BACKEND when neither the vendor nor the model is given", vendor)
	}
}

func seedBackendSettings(t *testing.T, sess state.Session) contracts.PluginConfig {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	var got contracts.PluginConfig
	backendfixture.DeclareWith(&contracts.Default, nil, func(_ context.Context, cfg contracts.PluginConfig) (contracts.Backend, error) {
		got = cfg
		return seedBackend{}, nil
	})
	if _, err := newSeedBackend(context.Background(), clitext.NewMessages(), sess, nil); err != nil {
		t.Fatalf("newSeedBackend: %v", err)
	}
	return got
}

func TestASeedBackendIsHandedTheLearnedSkillHomeOfItsWorktree(t *testing.T) {
	worktree := t.TempDir()
	got := seedBackendSettings(t, state.Session{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, Worktree: worktree})
	if want := skills.LearnedHome(worktree); got.Get("skill-root") != want {
		t.Fatalf("skill-root %q reached the backend, want %q", got.Get("skill-root"), want)
	}
}

func TestASeedBackendWithoutADirectoryIsHandedTheSkillHomeOfTheWorkingDirectory(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	got := seedBackendSettings(t, state.Session{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind})
	if want := skills.LearnedHome(cwd); got.Get("skill-root") != want {
		t.Fatalf("skill-root %q, want %q where a session with no directory projects its skills", got.Get("skill-root"), want)
	}
}

func TestASeedBackendIsHandedNoSkillRootThroughALinkedHome(t *testing.T) {
	worktree := t.TempDir()
	if err := os.Symlink(t.TempDir(), skills.LearnedHome(worktree)); err != nil {
		t.Fatal(err)
	}
	got := seedBackendSettings(t, state.Session{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, Worktree: worktree})
	if root, ok := got.Settings["skill-root"]; ok {
		t.Fatalf("skill-root %q through a linked .herrscher would open a directory outside the worktree to the vendor", root)
	}
}
