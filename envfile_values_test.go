package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFileDoesNotApplyASecretLine(t *testing.T) {
	cases := map[string]string{
		"secret name":                  "DISCORD_BOT_TOKEN=abc",
		"quoted secret name":           `DISCORD_BOT_TOKEN="abc"`,
		"base URL with a password":     "ANTHROPIC_BASE_URL=https://user:hunter2@api.example.com",
		"base URL with a secret query": "ANTHROPIC_BASE_URL=https://api.example.com/?token=abc",
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "herrscher.env")
			if err := os.WriteFile(path, []byte("HERRSCHER_TEST_PLAIN=applied\n"+line+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			key := line[:indexOfEquals(line)]
			unsetOnCleanup(t, "HERRSCHER_TEST_PLAIN", key)
			if err := loadEnvFile(t.Context(), testMessages(), path, testLang()); err != nil {
				t.Fatalf("loadEnvFile = %v, want no error for a secret line", err)
			}
			if _, set := os.LookupEnv(key); set {
				t.Fatalf("%s was applied from the file", key)
			}
			if got := os.Getenv("HERRSCHER_TEST_PLAIN"); got != "applied" {
				t.Fatalf("the plain setting beside it = %q, want it applied", got)
			}
		})
	}
}

func TestLoadHostEnvDoesNotApplyASecretLineOnTheImplicitPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("DISCORD_BOT_TOKEN=abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERRSCHER_ENV_FILE", path)
	unsetOnCleanup(t, "DISCORD_BOT_TOKEN")
	if err := loadHostEnv(testMessages()); err != nil {
		t.Fatalf("loadHostEnv = %v, want no error", err)
	}
	if _, set := os.LookupEnv("DISCORD_BOT_TOKEN"); set {
		t.Fatal("a secret line of the implicit file was applied")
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
				t.Fatalf("loadEnvFile(%s) = %v, want no error for an empty value", line, err)
			}
		})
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
	if got := os.Getenv("ANTHROPIC_BASE_URL"); got != "https://user@api.example.com" {
		t.Fatalf("ANTHROPIC_BASE_URL = %q, want it applied", got)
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

func indexOfEquals(line string) int {
	for index := range line {
		if line[index] == '=' {
			return index
		}
	}
	return len(line)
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
