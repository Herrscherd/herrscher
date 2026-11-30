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

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

type stateOwningStart struct {
	name string
	run  func(t *testing.T, options Options) error
}

func startServe(t *testing.T, options Options) error {
	t.Helper()
	return RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, options)
}

func startPromptRegistry(t *testing.T, options Options) error {
	t.Helper()
	options.OwnsState = true
	_, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, options)
	return err
}

func stateOwningStarts() []stateOwningStart {
	return []stateOwningStart{{"serve", startServe}, {"prompt registry", startPromptRegistry}}
}

func TestABadContextDeltaSettingRefusesTheStartBeforeTheMigrationWritesAnything(t *testing.T) {
	t.Setenv(EnvContextDelta, "sometimes")
	requireRefusedBeforeMigration(t, Options{}, "")
}

func TestAnUnknownCompactionStageRefusesTheStartBeforeTheMigrationWritesAnything(t *testing.T) {
	requireRefusedBeforeMigration(t, Options{CompactStack: []string{"nosuchstage"}}, "")
}

func TestAnUnreadableKeySourceRefusesTheStartBeforeTheMigrationWritesAnything(t *testing.T) {
	const keyEnv = "HERRSCHER_TEST_UNSET_KEY"
	t.Setenv(keyEnv, "")
	requireRefusedBeforeMigration(t, Options{}, `{"keys": {"providers": {"anthropic": {"sources": [{"name": "main", "key_env": "`+keyEnv+`"}]}}}}`)
}

func TestABadIssueTriggerRefusesTheStartBeforeTheMigrationWritesAnything(t *testing.T) {
	requireRefusedBeforeMigration(t, Options{}, `{"issueTriggers": {"owner/repo": {"period": "soon"}}}`)
}

func requireRefusedBeforeMigration(t *testing.T, base Options, configJSON string) {
	t.Helper()
	for _, start := range stateOwningStarts() {
		t.Run(start.name, func(t *testing.T) {
			requireStartRefusedBeforeMigration(t, start, base, configJSON)
		})
	}
}

func requireStartRefusedBeforeMigration(t *testing.T, start stateOwningStart, options Options, configJSON string) {
	t.Helper()
	path := writeFormat0State(t, []map[string]any{}, nil)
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
	options.StatePath, options.Runtime, options.Instance, options.Warnings = path, testRuntime(t), IDSetting{Value: "inst"}, &warnings
	if startErr := start.run(t, options); startErr == nil {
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
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var listenConfig net.ListenConfig
	taken, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead(taken)
	configPath := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(configPath, []byte(`{"deviceListen": "`+taken.Addr().String()+`"}`), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	err = RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, ConfigPath: configPath, Warnings: io.Discard})
	if !errors.Is(err, errInstanceLocked) {
		t.Fatalf("second serve on a taken instance = %v, want errInstanceLocked", err)
	}
}

func TestAStartThatFailsAfterTheMigrationReleasesTheInstanceItClaimed(t *testing.T) {
	path := writeFormat0State(t, []map[string]any{}, nil)
	keepLeakedFilesOpen(t)
	var listenConfig net.ListenConfig
	taken, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer closeRead(taken)
	configPath := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(configPath, []byte(`{"deviceListen": "`+taken.Addr().String()+`"}`), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	layout := testRuntime(t)
	var warnings bytes.Buffer
	err = RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, Instance: IDSetting{Value: "inst"}, ConfigPath: configPath, Warnings: &warnings})
	if err == nil {
		t.Fatal("start on a device address already in use succeeded")
	}
	if loadForMigration(t, path).Outdated() {
		t.Fatalf("the start failed before the migration (%v), want it to fail at the device listener", err)
	}
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatalf("instance lock after the failed start = %v, want it released", err)
	}
	release()
}

func TestASecondServeOnATakenInstanceRunsNoKeyCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	layout := testRuntime(t)
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	marker := filepath.Join(t.TempDir(), "ran")
	configPath := writeKeyCommandConfig(t, "touch "+marker+"; echo sk-test")
	err = RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, ConfigPath: configPath, Warnings: io.Discard})
	if !errors.Is(err, errInstanceLocked) {
		t.Fatalf("second serve on a taken instance = %v, want errInstanceLocked", err)
	}
	if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a serve refused for a taken instance ran the key command (stat = %v)", statErr)
	}
}

func TestAFailingKeyCommandReleasesTheInstanceItClaimed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("inst"); err != nil {
		t.Fatal(err)
	}
	layout := testRuntime(t)
	configPath := writeKeyCommandConfig(t, "exit 3")
	err := RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, ConfigPath: configPath, Warnings: io.Discard})
	if !errors.Is(err, keyproxy.ErrKeyCommand) {
		t.Fatalf("serve with a failing key command = %v, want ErrKeyCommand", err)
	}
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatalf("instance lock after the failed key command = %v, want it released", err)
	}
	release()
}

func writeKeyCommandConfig(t *testing.T, script string) string {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"keys": map[string]any{"providers": map[string]any{"anthropic": map[string]any{"sources": []map[string]any{{"name": "main", "key_cmd": []string{"sh", "-c", script}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.json")
	if writeErr := os.WriteFile(configPath, encoded, 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	return configPath
}

func keepLeakedFilesOpen(t *testing.T) {
	t.Helper()
	previous := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(previous) })
}
