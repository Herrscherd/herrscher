package host

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestModelsListAllShowsHiddenWhenRequested(t *testing.T) {
	registerPlugins(t, pluginsWithRetiredModel())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	statePath := filepath.Join(t.TempDir(), "state.json")
	listedModelsAt(t, statePath, pluginsWithRetiredModel())
	list := mountedLeaf(t, productionRegistry(t), []string{"models", "list"})

	plainRes, err := list.Run(context.Background(), contracts.Input{JSON: true, Args: map[string]string{"state": statePath}})
	if err != nil {
		t.Fatalf("models list --json: %v", err)
	}
	plain, err := renderResult(plainRes, true)
	if err != nil {
		t.Fatalf("models list --json: %v", err)
	}
	if strings.Contains(plain, `"id":"a-retired"`) {
		t.Fatalf("default listing offers the hidden model: %s", plain)
	}

	allRes, err := list.Run(context.Background(), contracts.Input{JSON: true, Args: map[string]string{"state": statePath, "all": "true"}})
	if err != nil {
		t.Fatalf("models list --all --json: %v", err)
	}
	all, err := renderResult(allRes, true)
	if err != nil {
		t.Fatalf("models list --all --json: %v", err)
	}
	if !strings.Contains(all, `"id":"a-retired"`) || !strings.Contains(all, `"hidden":true`) {
		t.Fatalf("--all does not list the hidden model marked hidden: %s", all)
	}
}

func TestHiddenModelFromEnvResolvesWithWarningAndNeverSwitches(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	t.Setenv("HERRSCHER_MODELS_HIDDEN", "a-visible")
	models := listedModels(t, pluginsWithRetiredModel())

	vendor, entry, err := chooseVendor("", "", "a-visible", pluginsWithRetiredModel(), models)
	if err != nil {
		t.Fatalf("chooseVendor on an env-hidden model: %v", err)
	}
	if vendor != "alpha" || entry.ID != "a-visible" {
		t.Fatalf("resolved %q on %q, want a-visible on alpha: the host must not switch", entry.ID, vendor)
	}
	if !strings.Contains(logs.String(), "hidden from the selector") || !strings.Contains(logs.String(), "a-visible") {
		t.Fatalf("no warning for the env-hidden model, logs: %s", logs.String())
	}
}

func pluginsWithRetiredModel() []contracts.Plugin {
	retired := nativeModel("a-retired")
	retired.Hidden = true
	return []contracts.Plugin{servingPlugin("alpha", nativeModel("a-visible"), retired)}
}
