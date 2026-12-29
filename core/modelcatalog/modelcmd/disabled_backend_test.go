package modelcmd

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func registerBackends(t *testing.T, kinds ...string) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for _, kind := range kinds {
		plugin.Default.Register(plugin.Plugin{Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend}})
	}
}

func TestADisabledBackendIsNotOffered(t *testing.T) {
	registerBackends(t, "cedar", "banyan")

	needs := Needs{BackendEnabled: func(vendor string) (bool, error) { return vendor != "cedar", nil }}
	offered, err := needs.enabledBackends()
	if err != nil {
		t.Fatalf("enabled backends: %v", err)
	}
	if len(offered) != 1 || offered[0].Manifest.Kind != "banyan" {
		t.Fatalf("enabled backends = %v, want only banyan", offered)
	}
}

func TestAnUnreadableConfigFailsTheModelListing(t *testing.T) {
	registerBackends(t, "cedar")
	unreadable := errors.New("config unreadable")

	needs := Needs{BackendEnabled: func(string) (bool, error) { return false, unreadable }}
	if _, err := needs.enabledBackends(); !errors.Is(err, unreadable) {
		t.Fatalf("enabled backends error = %v, want the unreadable config error", err)
	}
}
