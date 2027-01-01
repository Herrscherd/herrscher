package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/gateways"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/scope"
	"github.com/Herrscherd/herrscher/core/vault"
)

func declaredGatewayKeys(t *testing.T) []string {
	t.Helper()
	var keys []string
	declared := plugin.Default.Gateways()
	for i := range declared {
		p := &declared[i]
		for index := range p.Manifest.Config {
			if env := p.Manifest.Config[index].Env; env != "" {
				keys = append(keys, env)
			}
		}
	}
	if len(keys) == 0 {
		t.Skip("no compiled-in gateway declares an env-bound setting")
	}
	return keys
}

func envKeepsNoneOf(t *testing.T, keys []string) {
	t.Helper()
	for _, kv := range os.Environ() {
		for _, k := range keys {
			if strings.HasPrefix(kv, k+"=") {
				t.Fatalf("%s survived and rides into every vendor CLI a session spawns", k)
			}
		}
	}
}

func TestEveryCompiledInGatewayKeyIsScrubbedFromTheEnvironment(t *testing.T) {
	keys := declaredGatewayKeys(t)
	for _, k := range keys {
		t.Setenv(k, "s3cret")
	}

	t.Cleanup(host.CaptureGatewayConfig(plugin.Default.Gateways()))

	envKeepsNoneOf(t, keys)
}

func writeGatewaySettings(t *testing.T, keys []string) string {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "herrscher.env")
	var body strings.Builder
	var secrets []string
	for _, k := range keys {
		if !vault.IsSecretEnv(k) {
			body.WriteString(k + "=s3cret\n")
			continue
		}
		secrets = append(secrets, k)
	}
	if len(secrets) > 0 {
		if err := vault.Edit(t.Context(), vault.DefaultDir(), true, func(opened *vault.Editor) error {
			for _, k := range secrets {
				if err := opened.Set(vault.EnvName(k), vault.EnvKind, "s3cret"); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheEnvFileServePassesLeavesNoGatewayKeyBehind(t *testing.T) {
	keys := declaredGatewayKeys(t)
	path := writeGatewaySettings(t, keys)
	t.Cleanup(host.CaptureGatewayConfig(plugin.Default.Gateways()))

	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatal(err)
	}

	envKeepsNoneOf(t, keys)
}

func TestTheProductionSequenceStillResolvesEveryDeclaredGatewaySetting(t *testing.T) {
	keys := declaredGatewayKeys(t)
	path := writeGatewaySettings(t, keys)
	var stubs []plugin.Plugin
	for _, p := range plugin.Default.Gateways() {
		m := p.Manifest
		m.Kind = "stub-" + m.Kind
		stubs = append(stubs, plugin.Plugin{
			Manifest: m,
			Gateway: func(context.Context, contracts.PluginConfig) (plugin.GatewaySet, error) {
				return plugin.GatewaySet{Gateway: talker{}}, nil
			},
		})
	}

	t.Cleanup(host.CaptureGatewayConfig(plugin.Default.Gateways()))
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatal(err)
	}

	hub, err := gateways.Build(context.Background(), stubs, os.Getenv)
	if err != nil {
		t.Fatalf("no gateway resolved its config after the capture: %v", err)
	}
	if u := hub.Unconfigured(); len(u) > 0 {
		t.Fatalf("the capture emptied a setting nothing reads back: %v", u)
	}
}

func TestTheLaunchPathStillReadsWhatTheCaptureTookFromIt(t *testing.T) {
	t.Setenv("TERMINAL_PROJECT", "named-by-the-operator")

	t.Cleanup(host.CaptureGatewayConfig(plugin.Default.Gateways()))

	if got := scope.LaunchFromEnv(context.Background()).Project; got != "named-by-the-operator" {
		t.Fatalf(`herrscher "<task>" lost the project the operator named: got %q`, got)
	}
}
