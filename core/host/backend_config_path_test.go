package host

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
)

func TestTheConfigOfTheDaemonDecidesWhichBackendIsOff(t *testing.T) {
	t.Chdir(t.TempDir())
	defaultDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", defaultDir)
	custom := filepath.Join(t.TempDir(), "custom.json")
	statePath := filepath.Join(defaultDir, "state.json")
	plugins := []plugin.Plugin{servingPlugin("cedar", nativeModel("gum-5-cedar"))}
	registerPlugins(t, plugins)
	listedModelsAt(t, statePath, plugins)
	options := Options{
		Runtime:    testRuntime(t),
		StatePath:  statePath,
		DefaultCmd: "cedar",
		Language:   i18n.English,
		Warnings:   io.Discard,
		ConfigPath: custom,
		Instance:   instance.Request{Instance: instance.Setting{Value: "inst"}},
	}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the registry refused to start with a custom config: %v", err)
	}
	ctx := WithLocalOperator(t.Context())
	list := mountedLeaf(t, reg, []string{"models", "list"})
	listed := func() string {
		t.Helper()
		res, runErr := list.Run(ctx, command.Input{JSON: true, Args: map[string]string{"state": statePath}})
		if runErr != nil {
			t.Fatalf("models list --json: %v", runErr)
		}
		out, renderErr := renderResult(res, true)
		if renderErr != nil {
			t.Fatalf("models list --json: %v", renderErr)
		}
		return out
	}
	if !strings.Contains(listed(), "gum-5-cedar") {
		t.Fatalf("control: cedar is not listed before it is switched off")
	}

	if _, setErr := reg.Dispatch(ctx, []string{"config", "set", "--key", config.BackendEnabledKey("cedar"), "--value", "false"}); setErr != nil {
		t.Fatalf("config set: %v", setErr)
	}
	if loaded, loadErr := config.Load(custom); loadErr != nil || loaded.BackendEnabled("cedar") {
		t.Fatalf("config set did not write the daemon's config file %s: enabled = %v, err = %v", custom, loaded.BackendEnabled("cedar"), loadErr)
	}
	if _, statErr := os.Stat(filepath.Join(defaultDir, "config.json")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("config set wrote the default path as well: stat err = %v", statErr)
	}

	if out := listed(); strings.Contains(out, "gum-5-cedar") {
		t.Fatalf("models list still offers the model of a backend the daemon's config switches off: %s", out)
	}
	_, err = reg.Dispatch(ctx, []string{"session", "create", "--name", "demo", "--vendor", "cedar"})
	if _, refused := errors.AsType[*launch.BackendDisabledError](err); !refused {
		t.Fatalf("session create on the switched-off backend = %v, want a BackendDisabledError", err)
	}

	needs := options.healthNeeds(healthSources{messages: clitext.NewMessages(), instanceID: "inst", compaction: &compaction.Policy{}})
	if needs.BackendEnabled == nil {
		t.Fatal("health is not wired to the daemon's config")
	}
	enabled, err := needs.BackendEnabled("cedar")
	if err != nil || enabled {
		t.Fatalf("health reads cedar enabled = %v, err = %v, want disabled as the daemon config says", enabled, err)
	}
}
