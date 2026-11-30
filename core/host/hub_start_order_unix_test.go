//go:build unix

package host

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestABadContextDeltaSettingRefusesTheStartBeforeTheMigrationWritesAnything(t *testing.T) {
	path := writeFormat0State(t, []map[string]any{}, nil)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvContextDelta, "sometimes")
	var warnings bytes.Buffer
	err = RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: path, Runtime: testRuntime(t), Instance: IDSetting{Value: "inst"}, Warnings: &warnings})
	if err == nil {
		t.Fatal("start with an unknown context delta setting succeeded")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("a start refused for its context delta setting rewrote the state:\n%s", after)
	}
	if warnings.Len() != 0 {
		t.Fatalf("a start refused for its context delta setting announced %q", warnings.String())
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

func keepLeakedFilesOpen(t *testing.T) {
	t.Helper()
	previous := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(previous) })
}
