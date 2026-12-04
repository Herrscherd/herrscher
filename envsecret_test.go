package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const envSecretSentinel = "sk-root-env-sentinel-3a7c"

func TestEnvFileWithASecretLineIsRefusedWithItsKeyAndPath(t *testing.T) {
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	unsetEnv(t, "HERRSCHER_TEST_LEGACY_TOKEN")
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("HERRSCHER_TEST_LEGACY_TOKEN="+envSecretSentinel+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := loadEnvFile(t.Context(), clitext.NewMessages(), path, i18n.English)
	if !errors.Is(err, errLegacyEnvSecret) {
		t.Fatalf("loadEnvFile with a secret line = %v, want errLegacyEnvSecret", err)
	}
	if strings.Contains(err.Error(), envSecretSentinel) {
		t.Fatalf("the refusal echoes the secret value: %v", err)
	}
	if !strings.Contains(err.Error(), "HERRSCHER_TEST_LEGACY_TOKEN") || !strings.Contains(err.Error(), path) {
		t.Fatalf("the refusal %q does not name the key and the file", err)
	}
	if _, set := os.LookupEnv("HERRSCHER_TEST_LEGACY_TOKEN"); set {
		t.Fatal("a refused secret line was still loaded into the environment")
	}
}

func TestEnvFileWithAnEmptySecretLineIsAccepted(t *testing.T) {
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "herrscher.env")
	if err := os.WriteFile(path, []byte("HERRSCHER_TEST_EMPTY_TOKEN=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	unsetEnv(t, "HERRSCHER_TEST_EMPTY_TOKEN")
	if err := loadEnvFile(t.Context(), clitext.NewMessages(), path, i18n.English); err != nil {
		t.Fatalf("loadEnvFile with an empty secret line = %v, want no refusal", err)
	}
}

func TestVaultSecretsAreLoadedIntoTheEnvironmentAtStart(t *testing.T) {
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	const name = "HERRSCHER_TEST_VAULT_TOKEN"
	unsetEnv(t, name)
	opened, err := vault.OpenForWrite(vault.DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.Set(vault.EnvName(name), vault.EnvKind, envSecretSentinel); err != nil {
		t.Fatal(err)
	}
	if err := loadEnvFile(t.Context(), clitext.NewMessages(), filepath.Join(t.TempDir(), "absent.env"), i18n.English); err != nil {
		t.Fatalf("loadEnvFile: %v", err)
	}
	if got := os.Getenv(name); got != envSecretSentinel {
		t.Fatalf("environment %s = %q, want the vault secret", name, got)
	}
}

func unsetEnv(t *testing.T, name string) {
	t.Helper()
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Unsetenv(name); err != nil {
			t.Error(err)
		}
	})
}
