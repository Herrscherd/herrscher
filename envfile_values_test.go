package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFileAcceptsAnEmptySecretLineWhateverItsQuotes(t *testing.T) {
	for _, line := range []string{"DISCORD_BOT_TOKEN=", `DISCORD_BOT_TOKEN=""`, "DISCORD_BOT_TOKEN=''"} {
		t.Run(line, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "herrscher.env")
			if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			unsetOnCleanup(t, "DISCORD_BOT_TOKEN")
			if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
				t.Fatalf("loadEnvFile(%s) = %v, want no error for an empty value", line, err)
			}
		})
	}
}

func TestLoadEnvFileLocaleAndTimezoneAreApplied(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("TZ=Europe/Paris\nLANG=fr_FR.UTF-8\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TZ", "UTC")
	t.Setenv("LANG", "C")
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatalf("loadEnvFile = %v, want no error", err)
	}
}

func unsetOnCleanup(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		t.Cleanup(func() {
			if err := os.Unsetenv(name); err != nil {
				t.Errorf("unset %s: %v", name, err)
			}
		})
	}
}
