package settingscmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/stagingtest"
)

func TestEnvSetSweepsTheStagingFilesOfTheEnvFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "herrscher.env")
	if err := os.WriteFile(path, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, ".herrscher.env.4242600")
	fresh := filepath.Join(dir, ".herrscher.env.4242601")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)

	if _, err := newRig(t, path, nil).run(t.Context(), familyEnv, verbSet, "--key", "HERRSCHER_SWEEP_B", "--value", "2"); err != nil {
		t.Fatalf("env set: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
}

func TestConfigSetSweepsTheStagingFilesOfTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	stale := filepath.Join(dir, ".config.json.4242610")
	fresh := filepath.Join(dir, ".config.json.4242611")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)

	if _, err := newRig(t, path, nil).run(t.Context(), familyConfig, verbSet, "--key", "language", "--value", "fr"); err != nil {
		t.Fatalf("config set: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
}

func TestConfigUnsetSweepsTheStagingFilesOfTheConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"language":"fr"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, ".config.json.4242620")
	fresh := filepath.Join(dir, ".config.json.4242621")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)

	if _, err := newRig(t, path, nil).run(t.Context(), familyConfig, verbUnset, "--key", "language"); err != nil {
		t.Fatalf("config unset: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
}

func TestConfigSetTellsWhereTheCommentedFileWasSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	commented := []byte("{\n  // kept by hand\n  \"language\": \"fr\"\n}\n")
	if err := os.WriteFile(path, commented, 0o600); err != nil {
		t.Fatal(err)
	}

	reply, err := newRig(t, path, nil).run(t.Context(), familyConfig, verbSet, "--key", "language", "--value", "en")
	if err != nil {
		t.Fatalf("config set: %v", err)
	}

	aside := setAside(t, filepath.Dir(path))
	if !strings.Contains(reply, aside) {
		t.Fatalf("config set replied %q, want it to name %s", reply, aside)
	}
	if held, readErr := os.ReadFile(filepath.Clean(aside)); readErr != nil || !bytes.Equal(held, commented) {
		t.Fatalf("the file set aside holds %q, %v, want the commented one", held, readErr)
	}
}

func setAside(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "config.json" {
			return filepath.Join(dir, entry.Name())
		}
	}
	t.Fatal("no file was set aside")
	return ""
}
