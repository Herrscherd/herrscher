//go:build unix

package host

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func openAccessRuntime(t *testing.T) RuntimeLayout {
	t.Helper()
	layout := testRuntime(t)
	if err := os.Chmod(layout.Dir(), 0o777); err != nil {
		t.Fatal(err)
	}
	return layout
}

func stateWithStoredID(t *testing.T, instID string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetInstanceID(instID); err != nil {
		t.Fatal(err)
	}
	return path
}

func ownedStateRegistry(t *testing.T, path, instID string, layout RuntimeLayout) error {
	t.Helper()
	_, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: layout, StatePath: path, Instance: IDSetting{Value: instID}, Warnings: io.Discard, OwnsState: true})
	return err
}

func TestARegistryThatOwnsAStateWithAStoredIDBuildsOnAnOpenAccessRuntimeDir(t *testing.T) {
	path := stateWithStoredID(t, "inst")
	if err := ownedStateRegistry(t, path, "", openAccessRuntime(t)); err != nil {
		t.Fatalf("registry over a stored id with a 0777 runtime dir = %v, want it built", err)
	}
}

func TestARegistryThatOwnsAStateWithAStoredIDBuildsWhileAnotherDaemonHoldsTheID(t *testing.T) {
	path := stateWithStoredID(t, "inst")
	layout := testRuntime(t)
	release, err := lockInstance(newHostMessages(), layout, "inst")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := ownedStateRegistry(t, path, "", layout); err != nil {
		t.Fatalf("registry over a stored id held by another daemon = %v, want it built", err)
	}
}

func absentRuntime(t *testing.T) RuntimeLayout {
	t.Helper()
	layout, err := RuntimeAt(filepath.Join(testRuntime(t).Dir(), "missing", "run"))
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

type unusableRuntime struct {
	mode     os.FileMode
	needsUID bool
}

func unusableRuntimes() map[string]unusableRuntime {
	return map[string]unusableRuntime{
		"open to others (0777)":    {mode: 0o777},
		"open to the group (0755)": {mode: 0o755},
		"read only (0500)":         {mode: 0o500, needsUID: true},
	}
}

func chmodRuntime(t *testing.T, layout RuntimeLayout, unusable unusableRuntime) {
	t.Helper()
	if unusable.needsUID && os.Geteuid() == 0 {
		t.Skip("root writes into a 0500 directory")
	}
	if err := os.Chmod(layout.Dir(), unusable.mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(layout.Dir(), 0o700); err != nil {
			t.Error(err)
		}
	})
}

func TestARegistryThatOwnsAFreshStateWritesItsConfiguredIDWhenTheRuntimeDirCannotBeCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := ownedStateRegistry(t, path, "inst", absentRuntime(t)); err != nil {
		t.Fatalf("registry over a fresh state with an uncreatable runtime dir = %v, want it built", err)
	}
	if stored := loadForMigration(t, path).InstanceID; stored != "inst" {
		t.Fatalf("stored id = %q, want inst", stored)
	}
}

func TestARegistryThatOwnsAFreshStateWritesItsConfiguredIDWhenTheRuntimeDirIsUnusableForTheLock(t *testing.T) {
	for name, unusable := range unusableRuntimes() {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			layout := testRuntime(t)
			chmodRuntime(t, layout, unusable)
			if err := ownedStateRegistry(t, path, "inst", layout); err != nil {
				t.Fatalf("registry over a fresh state with an unusable runtime dir = %v, want it built", err)
			}
			if stored := loadForMigration(t, path).InstanceID; stored != "inst" {
				t.Fatalf("stored id = %q, want inst", stored)
			}
		})
	}
}

func TestARegistryThatOwnsAFreshStateWritesNoIDWhenADaemonOfThatIDAnswersOnAnUnusableRuntimeDir(t *testing.T) {
	for name, unusable := range unusableRuntimes() {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			layout := testRuntime(t)
			var config net.ListenConfig
			listener, err := config.Listen(t.Context(), "unix", CommandSocketPathIn(layout, "inst"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if closeErr := listener.Close(); closeErr != nil {
					t.Error(closeErr)
				}
			}()
			chmodRuntime(t, layout, unusable)
			if err := ownedStateRegistry(t, path, "inst", layout); err == nil {
				t.Fatal("registry over a fresh state while a daemon of that id answers was built")
			}
			if stored := loadForMigration(t, path).InstanceID; stored != "" {
				t.Fatalf("a refused registry wrote the id %q", stored)
			}
		})
	}
}
