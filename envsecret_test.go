package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

const envSecretSentinel = "sk-root-env-sentinel-3a7c"

func TestVaultSecretsAreLoadedIntoTheEnvironmentAtStart(t *testing.T) {
	keyring.MockInit()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	const name = "HERRSCHER_TEST_VAULT_TOKEN"
	unsetEnv(t, name)
	if err := vault.Edit(t.Context(), vault.DefaultDir(), true, func(opened *vault.Editor) error {
		return opened.Set(vault.EnvName(name), vault.EnvKind, envSecretSentinel)
	}); err != nil {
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
