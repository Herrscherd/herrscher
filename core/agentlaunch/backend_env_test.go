package agentlaunch

import (
	"context"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

func TestBuildBackendForRejectsUnknownModel(t *testing.T) {
	_, err := Build(context.Background(), clitext.NewMessages(), Request{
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
	_, err := Build(context.Background(), clitext.NewMessages(), Request{Vendor: backendfixture.Kind, Cmd: backendfixture.Kind})
	if err == nil {
		t.Fatal("BuildBackendFor spawned with no model under gateway-only. It would run on the local login")
	}
	if !strings.Contains(err.Error(), "gateway-only") {
		t.Fatalf("error does not name the policy that refused it: %v", err)
	}
}

func TestBuildBackendForWithoutModelIDKeepsCmdPath(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	backendfixture.Declare(&plugin.Default)
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: backendfixture.Kind, Category: contracts.CategoryBackend},
		Backend: func(context.Context, contracts.PluginConfig) (backend.Backend, error) {
			return stubBackend{}, nil
		},
	})

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, Kind: "oneshot",
	}); err != nil {
		t.Fatalf("cmd path (no ModelID) failed: %v", err)
	}
}

func gatewayPlugin(t *testing.T, gotCfg *contracts.PluginConfig) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	backendfixture.DeclareWith(&plugin.Default, []contracts.ModelSpec{{
		ID: "gw-opal", Label: "GW Opal", Arg: "opal", Route: contracts.RouteGateway,
	}}, func(_ context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
		*gotCfg = cfg
		return stubBackend{}, nil
	})
	t.Setenv("NEUBLOX_GATEWAY_URL", "https://gw.neublox.xyz")
	t.Setenv("NEUBLOX_GATEWAY_TOKEN", "tok-123")
}

func TestBuildBackendForInjectsResolvedGatewayEnv(t *testing.T) {
	var cfg contracts.PluginConfig
	gatewayPlugin(t, &cfg)

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{
		Cmd: backendfixture.Kind, ModelID: "gw-opal", Models: listedModels(t, plugin.Default.Backends()),
	}); err != nil {
		t.Fatalf("BuildBackendFor: %v", err)
	}
	raw, ok := cfg.Settings["env"]
	if !ok {
		t.Fatal(`no "env" setting handed to the plugin: the gateway credentials never reached the backend`)
	}
	env := backend.ParseEnvSetting(raw)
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
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	backendfixture.DeclareWith(&plugin.Default, []contracts.ModelSpec{{
		ID: "native-opal", Label: "Opal", Arg: "opal", Route: contracts.RouteNative,
	}}, func(_ context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
		*gotCfg = cfg
		return stubBackend{}, nil
	})
}

func TestBuildBackendForSetsModelSettingOnNativeRoute(t *testing.T) {
	var cfg contracts.PluginConfig
	nativePlugin(t, &cfg)

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{
		Cmd: backendfixture.Kind, ModelID: "native-opal", Models: listedModels(t, plugin.Default.Backends()),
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

	if _, err := Build(context.Background(), clitext.NewMessages(), Request{
		Cmd: backendfixture.Kind, ModelID: "gw-opal", Models: listedModels(t, plugin.Default.Backends()),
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
	plugin.Default.Register(plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "otherkind", Category: contracts.CategoryBackend},
		Backend: func(_ context.Context, c contracts.PluginConfig) (backend.Backend, error) {
			cfg = c
			return stubBackend{}, nil
		},
	})

	_, err := Build(context.Background(), clitext.NewMessages(), Request{
		Vendor: "otherkind", Cmd: "otherkind", ModelID: "gw-opal", Models: listedModels(t, plugin.Default.Backends()),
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
	if _, err := Build(context.Background(), clitext.NewMessages(), Request{
		Vendor: backendfixture.Kind, Cmd: backendfixture.Kind, ModelID: "native-opal", Models: listedModels(t, plugin.Default.Backends()),
	}); err != nil {
		t.Fatalf("matching vendor+model rejected: %v", err)
	}
}

func seedBackendSettings(t *testing.T, sess state.Session) contracts.PluginConfig {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	var got contracts.PluginConfig
	backendfixture.DeclareWith(&plugin.Default, nil, func(_ context.Context, cfg contracts.PluginConfig) (backend.Backend, error) {
		got = cfg
		return stubBackend{}, nil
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
