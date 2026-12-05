package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/forgecreds"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/vault"
)

func TestAnOldStateIsNeverReadNorChanged(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	isolateHome(t)
	configPath := fabricateOldState(t, dir)
	before := snapshotState(t, dir)
	unsetOnCleanup(t, "GATEWAY_BOT_TOKEN", "HERRSCHER_TEST_OLD_PLAIN")

	readings := startupReadings(t, dir, configPath)
	for _, known := range []string{"KNOWN-ENV-SECRET", "KNOWN-FORGE-SECRET", "KNOWN-CONNECTOR-SECRET", "KNOWN-CONFIG-KEY"} {
		if strings.Contains(readings, known) {
			t.Fatalf("the readings of the startup show %s: %s", known, readings)
		}
	}
	after := snapshotState(t, dir)
	delete(after, vaultLockName)
	delete(after, ".")
	delete(before, ".")
	if !snapshotsEqual(before, after) {
		t.Fatalf("the old state changed:\nbefore %v\nafter  %v", before, after)
	}
}

func fabricateOldState(t *testing.T, dir string) string {
	t.Helper()
	writeLegacy(t, filepath.Join(dir, "herrscher.env"), "GATEWAY_BOT_TOKEN=KNOWN-ENV-SECRET\nHERRSCHER_TEST_OLD_PLAIN=plain\n")
	writeLegacy(t, filepath.Join(dir, "forge-connections.json"), `{"hosts": {"github.com": {"access_token": "KNOWN-FORGE-SECRET"}}}`)
	if err := os.MkdirAll(filepath.Join(dir, "drives"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeLegacy(t, filepath.Join(dir, "drives", "secrets.json"), `{"r2": "KNOWN-CONNECTOR-SECRET"}`)
	configPath := filepath.Join(dir, "config.json")
	writeLegacy(t, configPath, `{"keys": {"providers": {"anthropic": {"sources": [{"name": "main", "key": "KNOWN-CONFIG-KEY"}]}}}}`)
	return configPath
}

func startupReadings(t *testing.T, dir, configPath string) string {
	t.Helper()
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("config.Load = %v", err)
	}
	loaded, err := keyproxy.Load(t.Context(), cfg.Keys, keyproxy.OSLoader())
	if !errors.Is(err, keyproxy.ErrDisabled) {
		t.Fatalf("keyproxy.Load = %v, %v, want no route for the old key", loaded, err)
	}
	if loadErr := loadEnvFile(t.Context(), testMessages(), filepath.Join(dir, "herrscher.env"), testLang()); loadErr != nil {
		t.Fatalf("loadEnvFile = %v", loadErr)
	}
	if _, set := os.LookupEnv("GATEWAY_BOT_TOKEN"); set {
		t.Fatal("the secret of herrscher.env reached the environment of the daemon and its sessions")
	}
	if got := os.Getenv("HERRSCHER_TEST_OLD_PLAIN"); got != "plain" {
		t.Fatalf("a plain setting of herrscher.env = %q, want it applied", got)
	}
	hosts, err := forgecreds.NewStore(dir).Hosts(t.Context())
	if err != nil || len(hosts) != 0 {
		t.Fatalf("forge hosts = %v, %v, want none read from the old file", hosts, err)
	}
	if _, statErr := os.Stat(vault.FilePath(dir)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the old state reached a vault: %v", statErr)
	}
	return fmt.Sprint(cfg.Ignored, cfg.Keys)
}

func snapshotsEqual(before, after map[string]entrySnapshot) bool {
	if len(before) != len(after) {
		return false
	}
	for path, entry := range before {
		other, ok := after[path]
		if !ok || other != entry {
			return false
		}
	}
	return true
}

const vaultLockName = "vault.lock"

type entrySnapshot struct {
	isDir   bool
	mode    fs.FileMode
	modTime time.Time
	content string
}

func writeLegacy(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}

func snapshotState(t *testing.T, dir string) map[string]entrySnapshot {
	t.Helper()
	entries := make(map[string]entrySnapshot)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		snapshot := entrySnapshot{isDir: entry.IsDir(), mode: info.Mode(), modTime: info.ModTime()}
		if !entry.IsDir() {
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			snapshot.content = string(raw)
		}
		entries[rel] = snapshot
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}
