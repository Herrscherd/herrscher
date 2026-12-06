package main

import (
	"os"
	"path/filepath"
	"testing"
)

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
