//go:build unix

package host

import (
	"io"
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

func TestARegistryThatOwnsAFreshStateWritesItsConfiguredIDWhenTheRuntimeDirIsUnusable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := ownedStateRegistry(t, path, "inst", openAccessRuntime(t)); err != nil {
		t.Fatalf("registry over a fresh state with a 0777 runtime dir = %v, want it built", err)
	}
	if stored := loadForMigration(t, path).InstanceID; stored != "inst" {
		t.Fatalf("stored id = %q, want inst", stored)
	}
}
