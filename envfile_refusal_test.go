package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFileRefusesASecretLineBeforeApplyingAnyLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	content := "HERRSCHER_TEST_BEFORE_SECRET=applied\nDISCORD_BOT_TOKEN=abc\nHERRSCHER_TEST_AFTER_SECRET=applied\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	unsetOnCleanup(t, "HERRSCHER_TEST_BEFORE_SECRET", "HERRSCHER_TEST_AFTER_SECRET")
	err := loadEnvFile(t.Context(), testMessages(), path, testLang())
	if !errors.Is(err, errLegacyEnvSecret) {
		t.Fatalf("loadEnvFile = %v, want errLegacyEnvSecret", err)
	}
	for _, name := range []string{"HERRSCHER_TEST_BEFORE_SECRET", "HERRSCHER_TEST_AFTER_SECRET"} {
		if _, set := os.LookupEnv(name); set {
			t.Fatalf("%s was applied although the file holds a secret", name)
		}
	}
}

func TestLoadHostEnvRefusesASecretLineOnTheImplicitPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("HERRSCHER_TEST_IMPLICIT=applied\nANTHROPIC_BASE_URL=https://u:p@api.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERRSCHER_ENV_FILE", path)
	unsetOnCleanup(t, "HERRSCHER_TEST_IMPLICIT")
	if err := loadHostEnv(testMessages()); !errors.Is(err, errLegacyEnvSecret) {
		t.Fatalf("loadHostEnv = %v, want errLegacyEnvSecret", err)
	}
	if _, set := os.LookupEnv("HERRSCHER_TEST_IMPLICIT"); set {
		t.Fatal("the implicit file was applied partly before its refusal")
	}
}

func TestLoadEnvFileAcceptsLocaleAndPlainBaseURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	content := "TZ=Europe/Paris\nLANG=fr_FR.UTF-8\nANTHROPIC_BASE_URL=https://api.example.com\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TZ", "UTC")
	t.Setenv("LANG", "C")
	t.Setenv("ANTHROPIC_BASE_URL", "")
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatalf("loadEnvFile = %v, want no refusal for non secret names", err)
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

func TestLoadEnvFileAcceptsAnEmptySecretLineWhateverItsQuotes(t *testing.T) {
	for _, line := range []string{"DISCORD_BOT_TOKEN=", `DISCORD_BOT_TOKEN=""`, "DISCORD_BOT_TOKEN=''"} {
		t.Run(line, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "herrscher.env")
			if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			unsetOnCleanup(t, "DISCORD_BOT_TOKEN")
			if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
				t.Fatalf("loadEnvFile(%s) = %v, want no refusal for an empty value", line, err)
			}
		})
	}
}

func TestLoadEnvFileRefusesAQuotedSecretValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte(`DISCORD_BOT_TOKEN="abc"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); !errors.Is(err, errLegacyEnvSecret) {
		t.Fatalf("loadEnvFile = %v, want errLegacyEnvSecret for a quoted value", err)
	}
}

func TestLoadEnvFileAcceptsABaseURLWithoutPassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("ANTHROPIC_BASE_URL=https://user@api.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unsetOnCleanup(t, "ANTHROPIC_BASE_URL")
	if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
		t.Fatalf("loadEnvFile = %v, want a base URL without password accepted", err)
	}
}
