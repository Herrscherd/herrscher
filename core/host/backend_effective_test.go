package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheLaunchRuleRunsTheVendorOfTheModel(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	plugins := fakePlugins()
	registerPlugins(t, plugins)

	got, err := launchVendor(listedModels(t, plugins), "", "b-native", "")
	if err != nil {
		t.Fatalf("launchVendor: %v", err)
	}
	if got != "beta" {
		t.Fatalf("launch vendor = %q, want beta, the owner of model b-native", got)
	}
}

func TestAnUnreadableConfigIsAnErrorForTheBackendCheck(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	enabled, err := Options{ConfigPath: broken}.backendEnabled()("cedar")
	if err == nil {
		t.Fatalf("backend check on an unreadable config = %v, want an error", enabled)
	}
	if enabled {
		t.Fatal("an unreadable config must never report the backend enabled")
	}
}
