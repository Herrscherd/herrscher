//go:build unix

package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlock"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/vault"
)

func startServe(t *testing.T, options Options) error {
	t.Helper()
	return RunHub(t.Context(), clitext.NewMessages(), nil, nil, options)
}

func TestAnUnknownCompactionStageRefusesTheStartBeforeItWritesAnything(t *testing.T) {
	requireRefusedBeforeAnyWrite(t, Options{CompactStack: []string{"nosuchstage"}}, "")
}

func TestAMissingVaultKeySourceRefusesTheStartBeforeItWritesAnything(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	requireRefusedBeforeAnyWrite(t, Options{}, `{"keys": {"providers": {"testpool": {"sources": [{"name": "main", "vault": "absent-entry"}]}}}}`)
}

func TestAConfigFileThatIsNotJSONRefusesTheStartBeforeItWritesAnything(t *testing.T) {
	requireRefusedBeforeAnyWrite(t, Options{}, `{"issueTriggers": {"forge.example.test/owner/repo": {"labels": ["ready"]}}`)
}

func requireRefusedBeforeAnyWrite(t *testing.T, options Options, configJSON string) {
	t.Helper()
	path := writeCurrentState(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if configJSON != "" {
		options.ConfigPath = filepath.Join(t.TempDir(), "config.json")
		if writeErr := os.WriteFile(options.ConfigPath, []byte(configJSON), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	var warnings bytes.Buffer
	options.StatePath, options.Runtime, options.Instance, options.Warnings = path, testRuntime(t), instance.Request{Instance: instance.Setting{Value: "inst"}}, &warnings
	if startErr := startServe(t, options); startErr == nil {
		t.Fatal("start with a bad setting succeeded")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("a start refused for a bad setting rewrote the state:\n%s", after)
	}
	if warnings.Len() != 0 {
		t.Fatalf("a start refused for a bad setting announced %q", warnings.String())
	}
}

func TestASecondServeOnATakenInstanceReportsTheInstanceBeforeBindingDevices(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	layout := testRuntime(t)
	release, err := daemonlock.Instance(layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var listenConfig net.ListenConfig
	taken, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(taken)
	configPath := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(configPath, []byte(`{"deviceListen": "`+taken.Addr().String()+`"}`), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	err = RunHub(t.Context(), clitext.NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, ConfigPath: configPath, Warnings: io.Discard})
	if _, held := errors.AsType[*daemonlock.InstanceHeldError](err); !held {
		t.Fatalf("second serve on a taken instance = %v, want the instance refused", err)
	}
}

func TestAStartThatFailsAtItsDeviceListenerReleasesTheInstanceItClaimed(t *testing.T) {
	path := writeCurrentState(t)
	keepLeakedFilesOpen(t)
	var listenConfig net.ListenConfig
	taken, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(taken)
	configPath := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(configPath, []byte(`{"deviceListen": "`+taken.Addr().String()+`"}`), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	layout := testRuntime(t)
	var warnings bytes.Buffer
	err = RunHub(t.Context(), clitext.NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, Instance: instance.Request{Instance: instance.Setting{Value: "inst"}}, ConfigPath: configPath, Warnings: &warnings})
	if err == nil {
		t.Fatal("start on a device address already in use succeeded")
	}
	release, err := daemonlock.Instance(layout, "inst")
	if err != nil {
		t.Fatalf("instance lock after the failed start = %v, want it released", err)
	}
	release()
}

func TestASecondServeOnATakenInstanceReadsNoVaultKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	layout := testRuntime(t)
	release, err := daemonlock.Instance(layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	storeVaultKey(t, "arbor-main")
	configPath := writeVaultKeyConfig(t)
	err = RunHub(t.Context(), clitext.NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, ConfigPath: configPath, Warnings: io.Discard})
	if _, held := errors.AsType[*daemonlock.InstanceHeldError](err); !held {
		t.Fatalf("second serve on a taken instance = %v, want the instance refused", err)
	}
}

func TestAMissingVaultKeyReleasesTheInstanceItClaimed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	layout := testRuntime(t)
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	configPath := writeVaultKeyConfig(t)
	err := RunHub(t.Context(), clitext.NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, ConfigPath: configPath, Warnings: io.Discard})
	if !errors.Is(err, vault.ErrNotFound) {
		t.Fatalf("serve with a missing vault key = %v, want vault.ErrNotFound", err)
	}
	release, err := daemonlock.Instance(layout, "inst")
	if err != nil {
		t.Fatalf("instance lock after the failed key command = %v, want it released", err)
	}
	release()
}

func storeVaultKey(t *testing.T, name string) {
	t.Helper()
	if err := vault.Edit(t.Context(), vault.DefaultDir(), true, func(opened *vault.Editor) error {
		return opened.Set(name, "api_key", "sk-test-vault-key")
	}); err != nil {
		t.Fatal(err)
	}
}

func writeVaultKeyConfig(t *testing.T) string {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"keys": map[string]any{"providers": map[string]any{backendfixture.Provider: map[string]any{"sources": []map[string]any{{"name": "main", "vault": "arbor-main"}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(configPath, encoded, 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	return configPath
}

func writeCurrentState(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	return path
}

func keepLeakedFilesOpen(t *testing.T) {
	t.Helper()
	previous := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(previous) })
}
