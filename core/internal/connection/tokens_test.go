package connection_test

import (
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/vault"
)

func TestVaultNameOfATokenConnectionIsItsProfileName(t *testing.T) {
	if got := connection.VaultEntry("testbackend:work"); got != backendfixture.TokenVaultPrefix+"work" {
		t.Fatalf("vault name = %q, want %swork", got, backendfixture.TokenVaultPrefix)
	}
}

func TestTokenVaultRoundTripsThroughTheVaultPackage(t *testing.T) {
	keyring.MockInit()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	if err := connection.NewTokens(dir).Store(t.Context(), "testbackend:perso", secretToken); err != nil {
		t.Fatal(err)
	}
	opened, err := vault.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	value, err := opened.Value(backendfixture.TokenVaultPrefix + "perso")
	if err != nil || value != secretToken {
		t.Fatalf("vault value = %q, %v; want the token under the perso profile", value, err)
	}
}

func TestWithoutAVaultNoConnectionHoldsAToken(t *testing.T) {
	load, err := connection.NewTokens(t.TempDir()).Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if token, held, err := load(t.Context(), "testbackend:work"); err != nil || held || token != "" {
		t.Fatalf("load = %q, %v, %v; want no token and no error", token, held, err)
	}
}
