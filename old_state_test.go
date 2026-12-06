package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

func TestAnOldStateIsNotReadAndStaysAsItWas(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", dir)
	isolateOldStateHome(t)
	const forgeValue = "KNOWN-FORGE-SECRET"
	const connectorValue = "KNOWN-CONNECTOR-SECRET"
	const keyValue = "KNOWN-CONFIG-KEY"
	writeOldStateFile(t, filepath.Join(dir, "forge-connections.json"), `{"hosts": {"github.com": {"access_token": "`+forgeValue+`"}}}`)
	if err := os.MkdirAll(filepath.Join(dir, "drives"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeOldStateFile(t, filepath.Join(dir, "drives", "secrets.json"), `{"r2": "`+connectorValue+`"}`)
	configPath := filepath.Join(dir, "config.json")
	writeOldStateFile(t, configPath, `{"keys": {"providers": {"anthropic": {"sources": [{"name": "main", "key": "`+keyValue+`"}]}}}}`)
	before := snapshotOldState(t, dir)

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("config.Load = %v", err)
	}
	if _, err := keyproxy.Load(t.Context(), cfg.Keys, keyproxy.OSLoader()); err == nil {
		t.Fatal("the proxy holds a route for the key of the old config.json")
	}
	shown := fmt.Sprint(cfg.Keys, cfg.Ignored)
	for _, value := range []string{forgeValue, connectorValue, keyValue} {
		if strings.Contains(shown, value) {
			t.Fatalf("the config shows %s: %s", value, shown)
		}
	}
	if after := snapshotOldState(t, dir); !maps.Equal(before, after) {
		t.Fatalf("the old state changed:\nbefore %v\nafter  %v", before, after)
	}
}

func writeOldStateFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func isolateOldStateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}

func snapshotOldState(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries := make(map[string]string)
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
		content := ""
		if !entry.IsDir() {
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			content = string(raw)
		}
		entries[rel] = fmt.Sprint(info.Mode(), info.ModTime().UnixNano(), content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}
