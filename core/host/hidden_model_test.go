package host

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestModelsListAllShowsHiddenWhenRequested(t *testing.T) {
	registerPlugins(t, pluginsWithRetiredModel())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	statePath := filepath.Join(t.TempDir(), "state.json")
	listedModelsAt(t, statePath, pluginsWithRetiredModel())
	list := mountedLeaf(t, productionRegistry(t), []string{"models", "list"})

	plainRes, err := list.Run(context.Background(), command.Input{JSON: true, Args: map[string]string{"state": statePath}})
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

	allRes, err := list.Run(context.Background(), command.Input{JSON: true, Args: map[string]string{"state": statePath, "all": "true"}})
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

func pluginsWithRetiredModel() []plugin.Plugin {
	retired := nativeModel("a-retired")
	retired.Hidden = true
	return []plugin.Plugin{servingPlugin("alpha", nativeModel("a-visible"), retired)}
}
