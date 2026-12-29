package connectors

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/connector"
)

func TestASecretAbsentFromTheVaultIsReportedMissing(t *testing.T) {
	catalog := Open(t.TempDir(), testFamily)
	secret, err := instanceSecrets{catalog: catalog, name: "gdrive", sole: "secret"}.Secret(t.Context(), "secret")
	if !errors.Is(err, connector.ErrSecretMissing) {
		t.Fatalf("Secret = %v, want connector.ErrSecretMissing", err)
	}
	if value := secret.Reveal(); value != "" {
		t.Fatalf("Secret returned a value with the error: %q", value)
	}
}
