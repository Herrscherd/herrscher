package main

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/config"
)

const knownSecret = "tok-known-value"

type entrySnapshot struct {
	isDir   bool
	mode    fs.FileMode
	modTime time.Time
	content string
}

func TestARefusedStartLeavesTheOldStateUntouched(t *testing.T) {
	cases := map[string]struct {
		fabricate func(t *testing.T, dir string) string
		extra     func(path string) []string
		load      bool
		want      []string
	}{
		"forge connections file": {
			fabricate: func(t *testing.T, dir string) string {
				t.Helper()
				return writeLegacy(t, filepath.Join(dir, "forge-connections.json"), `{"github.com":{"access_token":"`+knownSecret+`"}}`)
			},
			want: []string{"forge-connections.json", "herrscher connect"},
		},
		"connector secrets file": {
			fabricate: func(t *testing.T, dir string) string {
				t.Helper()
				if err := os.MkdirAll(filepath.Join(dir, "drives"), 0o700); err != nil {
					t.Fatal(err)
				}
				return writeLegacy(t, filepath.Join(dir, "drives", "secrets.json"), `{"r2":"`+knownSecret+`"}`)
			},
			want: []string{"drives", "secrets.json", "herrscher drive remove <name>", "herrscher drive add <name> --kind <kind>"},
		},
		"secret line in the env file": {
			fabricate: func(t *testing.T, dir string) string {
				t.Helper()
				return writeLegacy(t, filepath.Join(dir, "herrscher.env"), "DISCORD_BOT_TOKEN="+knownSecret+"\n")
			},
			extra: func(path string) []string { return []string{"-env-file", path} },
			want:  []string{"DISCORD_BOT_TOKEN", "herrscher.env", "herrscher env set DISCORD_BOT_TOKEN"},
		},
		"key value in config.json": {
			fabricate: func(t *testing.T, dir string) string {
				t.Helper()
				return writeLegacy(t, filepath.Join(dir, "config.json"), `{"keys":{"providers":{"anthropic":{"sources":[{"name":"main","key":"`+knownSecret+`"}]}}}}`)
			},
			extra: func(path string) []string { return []string{"-config", path} },
			load:  true,
			want:  []string{"anthropic", "config.json", "herrscher vault set main"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			refuseOldState(t, tc.fabricate, tc.extra, tc.load, tc.want)
		})
	}
}

func refuseOldState(t *testing.T, fabricate func(*testing.T, string) string, extra func(string) []string, load bool, want []string) {
	t.Helper()
	dir := t.TempDir()
	legacy := fabricate(t, dir)
	before := snapshotState(t, dir)
	args := []string{"-state", filepath.Join(dir, "state.json")}
	if extra != nil {
		args = append(args, extra(legacy)...)
	}
	cfg := config.Config{}
	if load {
		loaded, err := config.Load(legacy)
		if err != nil {
			t.Fatal(err)
		}
		cfg = loaded
	}
	err := refuseStart(t, cfg, i18n.English, args)
	requireFragments(t, "en", errText(t, err), want)
	if strings.Contains(err.Error(), knownSecret) {
		t.Fatalf("refusal shows the secret: %v", err)
	}
	if after := snapshotState(t, dir); !maps.Equal(before, after) {
		t.Fatalf("the state directory changed during the refusal:\nbefore %v\nafter  %v", before, after)
	}
}

func writeLegacy(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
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
