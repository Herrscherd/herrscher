package host

import (
	"context"
	"os"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/gateways"
)

func gatewayDeclaring(env ...string) plugin.Plugin {
	var cfg []contracts.Setting
	for _, e := range env {
		cfg = append(cfg, contracts.Setting{Key: strings.ToLower(e), Env: e, Required: true})
	}
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "chat", Category: contracts.CategoryGateway, Config: cfg},
		Gateway: func(context.Context, contracts.PluginConfig) (plugin.GatewaySet, error) {
			return plugin.GatewaySet{Gateway: fakeGateway{}}, nil
		},
	}
}

func envHas(key string) bool {
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, key+"=") {
			return true
		}
	}
	return false
}

func TestADeclaredGatewayKeyLeavesNothingInTheEnvironmentABridgeInherits(t *testing.T) {
	const key = "TEST_SCRUBBED_TOKEN"
	t.Setenv(key, "s3cret")

	CaptureGatewayConfig([]plugin.Plugin{gatewayDeclaring(key)})

	if envHas(key) {
		t.Fatal("the key is still in os.Environ(), which is exactly what the supervisor hands every bridge child")
	}
	if got := envx.Getenv(key); got != "s3cret" {
		t.Fatalf("the capture lost the value: got %q, want %q", got, "s3cret")
	}
}

func TestAKeyNoManifestDeclaresSurvivesTheCapture(t *testing.T) {
	t.Setenv("TEST_UNDECLARED_TOKEN", "s3cret")
	t.Setenv("ARBOR_API_KEY", "operator-key")

	CaptureGatewayConfig([]plugin.Plugin{gatewayDeclaring("TEST_UNDECLARED_TOKEN")})

	if !envHas("ARBOR_API_KEY") {
		t.Fatal("the capture took a key no gateway manifest declares")
	}
}

func TestARealEnvironmentValueSurvivesAnEnvFileThatDisagrees(t *testing.T) {
	const key = "TEST_PRECEDENCE_TOKEN"
	t.Setenv(key, "from-the-environment")
	plugins := []plugin.Plugin{gatewayDeclaring(key)}

	CaptureGatewayConfig(plugins)
	t.Setenv(key, "from-the-file")
	CaptureGatewayConfig(plugins)

	if envHas(key) {
		t.Fatal("a value that reappeared was left in the environment")
	}
	if got := envx.Getenv(key); got != "from-the-environment" {
		t.Fatalf("the file outranked the real environment, which reverses the loader's own precedence: got %q", got)
	}
}

func TestAValueTheEnvFileBringsAfterAnEmptyCaptureIsStillTaken(t *testing.T) {
	const key = "TEST_LATE_ARRIVAL_TOKEN"
	plugins := []plugin.Plugin{gatewayDeclaring(key)}

	CaptureGatewayConfig(plugins)
	t.Setenv(key, "from-the-file")
	CaptureGatewayConfig(plugins)

	if envHas(key) {
		t.Fatal("the value the env file brought was left in the environment")
	}
	if got := envx.Getenv(key); got != "from-the-file" {
		t.Fatalf("the first, empty capture wiped what serve --env-file loaded next: got %q", got)
	}
}

func TestABackendPluginsSettingsAreNotTheCapturesBusiness(t *testing.T) {
	t.Setenv("TEST_BACKEND_KEY", "operator-key")
	backend := plugin.Plugin{
		Manifest: contracts.Manifest{
			Kind:     "banyan",
			Category: contracts.CategoryBackend,
			Config:   []contracts.Setting{{Key: "key", Env: "TEST_BACKEND_KEY"}},
		},
	}

	CaptureGatewayConfig([]plugin.Plugin{backend})

	if !envHas("TEST_BACKEND_KEY") {
		t.Fatal("the capture took a backend's setting, which the vendor CLI needs to run")
	}
}

func TestStartupStillBuildsAGatewayWhoseKeyTheCaptureEmptied(t *testing.T) {
	const key = "TEST_HUB_TOKEN"
	t.Setenv(key, "s3cret")
	plugins := []plugin.Plugin{gatewayDeclaring(key)}

	CaptureGatewayConfig(plugins)

	hub, err := gateways.Build(context.Background(), plugins, os.Getenv)
	if err != nil {
		t.Fatalf("the gateways failed to build on an environment its own capture emptied: %v", err)
	}
	if _, ok := hub.Get("chat"); !ok {
		t.Fatal("the gateway did not build")
	}
}
