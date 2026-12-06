package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgecreds"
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
	if _, proxyErr := keyproxy.Load(t.Context(), cfg.Keys, keyproxy.OSLoader()); proxyErr == nil {
		t.Fatal("the proxy holds a route for the key of the old config.json")
	}
	hosts, err := forgecreds.NewStore(dir).Hosts(t.Context())
	if err != nil || len(hosts) != 0 {
		t.Fatalf("forge hosts = %v, %v, want none read from the old file", hosts, err)
	}
	github, err := contracts.ParseForgeHost("github.com")
	if err != nil {
		t.Fatal(err)
	}
	record, found, err := forgecreds.NewStore(dir).Get(t.Context(), github)
	if err != nil || found {
		t.Fatalf("forge record = %v, found %v, %v, want none read from the old file", record, found, err)
	}
	instances, err := connectors.Open(dir, "drive").Load()
	if err != nil || len(instances) != 0 {
		t.Fatalf("connector instances = %v, %v, want none read from the old file", instances, err)
	}
	shown := fmt.Sprint(cfg.Keys, cfg.Ignored, hosts, record, instances)
	for _, value := range []string{forgeValue, connectorValue, keyValue} {
		if strings.Contains(shown, value) {
			t.Fatalf("the readings show %s: %s", value, shown)
		}
	}
	after := snapshotOldState(t, dir)
	if before["."].mode != after["."].mode {
		t.Fatalf("the mode of the state directory changed from %v to %v", before["."].mode, after["."].mode)
	}
	requireEmptyVaultLock(t, dir)
	delete(after, vaultLockEntry)
	delete(after, ".")
	delete(before, ".")
	if !maps.Equal(before, after) {
		t.Fatalf("the old state changed:\nbefore %v\nafter  %v", before, after)
	}
}

const vaultLockEntry = "vault.lock"

func requireEmptyVaultLock(t *testing.T, dir string) {
	t.Helper()
	info, err := os.Lstat(filepath.Join(dir, vaultLockEntry))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Size() != 0 || info.Mode().Perm() != 0o600 {
		t.Fatalf("the vault lock is not an empty regular file of mode 0600: %v, %d bytes", info.Mode(), info.Size())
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

type oldStateEntry struct {
	mode fs.FileMode
	text string
}

func snapshotOldState(t *testing.T, dir string) map[string]oldStateEntry {
	t.Helper()
	entries := make(map[string]oldStateEntry)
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
		entries[rel] = oldStateEntry{mode: info.Mode(), text: fmt.Sprint(info.ModTime().UnixNano(), content)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}
