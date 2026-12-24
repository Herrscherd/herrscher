package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func stateDirWithConfig(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func configuredDevices(t *testing.T) (*cli.Registry, *state.State) {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestDevices(t, reg, st, time.Now, deviceListenConfigured(clitext.NewMessages()))
	return reg, st
}

func TestDevicePairIsNotBlockedByAContextDeltaReadAsOff(t *testing.T) {
	stateDirWithConfig(t, `{"contextDelta":{"enabled":"maybe"},"deviceListen":"127.0.0.1:7443"}`)
	reg, _ := configuredDevices(t)
	out, err := dispatchText(t.Context(), reg, []string{"device", "pair"})
	if err != nil {
		t.Fatalf("device pair beside a contextDelta read as off: %v", err)
	}
	if strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair with a configured listener warned:\n%s", out)
	}
}

func TestDevicePairRefusesToOpenAWindowWhenConfigIsUnreadable(t *testing.T) {
	stateDirWithConfig(t, `{"deviceListen":`)
	reg, st := configuredDevices(t)
	if _, err := dispatchText(t.Context(), reg, []string{"device", "pair"}); err == nil {
		t.Fatal("device pair with an unreadable config.json must fail, not assume no listener")
	}
	if st.DeviceRegistry().Pairing != nil {
		t.Fatal("a pairing window must not open while config.json cannot be read")
	}
}

func TestDevicePairWarnsWhenValidConfigHasNoDeviceListener(t *testing.T) {
	stateDirWithConfig(t, `{}`)
	reg, _ := configuredDevices(t)
	out, err := dispatchText(t.Context(), reg, []string{"device", "pair"})
	if err != nil {
		t.Fatalf("device pair with a valid config: %v", err)
	}
	if !strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair without a listener did not warn about deviceListen:\n%s", out)
	}
}

func TestDevicePairDoesNotWarnWhenValidConfigHasADeviceListener(t *testing.T) {
	stateDirWithConfig(t, `{"deviceListen":"127.0.0.1:7443"}`)
	reg, _ := configuredDevices(t)
	out, err := dispatchText(t.Context(), reg, []string{"device", "pair"})
	if err != nil {
		t.Fatalf("device pair with a listener configured: %v", err)
	}
	if strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair with a configured listener still warned:\n%s", out)
	}
}
