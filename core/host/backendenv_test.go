package host

import (
	"context"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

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
