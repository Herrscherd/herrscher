package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func stateDirWithConfig(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDevicePairIsNotBlockedByAContextDeltaReadAsOff(t *testing.T) {
	stateDirWithConfig(t, `{"contextDelta":{"enabled":"maybe"},"deviceListen":"127.0.0.1:7443"}`)
	reg, _ := deviceRegistryListening(t, deviceListenConfigured(clitext.NewMessages()))
	out, err := dispatchDevice(t, reg, "device", "pair")
	if err != nil {
		t.Fatalf("device pair beside a contextDelta read as off: %v", err)
	}
	if strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair with a configured listener warned:\n%s", out)
	}
}

func TestDevicePairRefusesToOpenAWindowWhenConfigIsUnreadable(t *testing.T) {
	stateDirWithConfig(t, `{"deviceListen":`)
	reg, st := deviceRegistryListening(t, deviceListenConfigured(clitext.NewMessages()))
	if _, err := dispatchDevice(t, reg, "device", "pair"); err == nil {
		t.Fatal("device pair with an unreadable config.json must fail, not assume no listener")
	}
	if st.DeviceRegistry().Pairing != nil {
		t.Fatal("a pairing window must not open while config.json cannot be read")
	}
}

func TestDevicePairWarnsWhenValidConfigHasNoDeviceListener(t *testing.T) {
	stateDirWithConfig(t, `{}`)
	reg, _ := deviceRegistryListening(t, deviceListenConfigured(clitext.NewMessages()))
	out, err := dispatchDevice(t, reg, "device", "pair")
	if err != nil {
		t.Fatalf("device pair with a valid config: %v", err)
	}
	if !strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair without a listener did not warn about deviceListen:\n%s", out)
	}
}

func TestDevicePairDoesNotWarnWhenValidConfigHasADeviceListener(t *testing.T) {
	stateDirWithConfig(t, `{"deviceListen":"127.0.0.1:7443"}`)
	reg, _ := deviceRegistryListening(t, deviceListenConfigured(clitext.NewMessages()))
	out, err := dispatchDevice(t, reg, "device", "pair")
	if err != nil {
		t.Fatalf("device pair with a listener configured: %v", err)
	}
	if strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair with a configured listener still warned:\n%s", out)
	}
}
