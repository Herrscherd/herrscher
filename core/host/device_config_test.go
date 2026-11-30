package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func stateDirWithConfig(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDevicePairRefusesToOpenAWindowWhenContextDeltaIsInvalid(t *testing.T) {
	stateDirWithConfig(t, `{"contextDelta":{"enabled":"maybe"}}`)
	reg, st := deviceRegistryListening(t, deviceListenConfigured(newHostMessages()))
	_, err := dispatchDevice(t, reg, "device", "pair", "--role", "observer")
	var switchErr config.ContextDeltaValueError
	if !errors.As(err, &switchErr) || switchErr.Raw != `"maybe"` {
		t.Fatalf("device pair with an invalid contextDelta = %v, want the ContextDeltaValueError for \"maybe\"", err)
	}
	if pending := st.DeviceRegistry().Pairing; pending != nil && pending.Pending != nil {
		t.Fatal("a pairing window must not open while config.json cannot be read")
	}
	english := err.Error()
	if !strings.Contains(english, "contextDelta.enabled") {
		t.Fatalf("the refusal does not name the key: %q", english)
	}
	french := localizeHostError(newHostMessages(), clitext.NewMessages(), i18n.French, err).Error()
	if french == english {
		t.Fatalf("the refusal is not localized for French: %q", french)
	}
}

func TestDevicePairRefusesToOpenAWindowWhenConfigIsUnreadable(t *testing.T) {
	stateDirWithConfig(t, `{"deviceListen":`)
	reg, st := deviceRegistryListening(t, deviceListenConfigured(newHostMessages()))
	if _, err := dispatchDevice(t, reg, "device", "pair"); err == nil {
		t.Fatal("device pair with an unreadable config.json must fail, not assume no listener")
	}
	if pending := st.DeviceRegistry().Pairing; pending != nil && pending.Pending != nil {
		t.Fatal("a pairing window must not open while config.json cannot be read")
	}
}

func TestDevicePairWarnsWhenValidConfigHasNoDeviceListener(t *testing.T) {
	stateDirWithConfig(t, `{}`)
	reg, _ := deviceRegistryListening(t, deviceListenConfigured(newHostMessages()))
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
	reg, _ := deviceRegistryListening(t, deviceListenConfigured(newHostMessages()))
	out, err := dispatchDevice(t, reg, "device", "pair")
	if err != nil {
		t.Fatalf("device pair with a listener configured: %v", err)
	}
	if strings.Contains(out, "deviceListen") {
		t.Fatalf("device pair with a configured listener still warned:\n%s", out)
	}
}
