package connectors

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestASecretAbsentFromTheVaultIsReportedMissing(t *testing.T) {
	catalog := Open(t.TempDir(), testFamily)
	secret, err := instanceSecrets{catalog: catalog, name: "gdrive", sole: "secret"}.Secret(t.Context(), "secret")
	if !errors.Is(err, contracts.ErrConnectorSecretMissing) {
		t.Fatalf("Secret = %v, want ErrConnectorSecretMissing", err)
	}
	if value := secret.Reveal(); value != "" {
		t.Fatalf("Secret returned a value with the error: %q", value)
	}
}
