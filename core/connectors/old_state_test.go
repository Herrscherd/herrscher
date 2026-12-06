package connectors

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAnOldConnectorSecretFileIsNotReadAsASecret(t *testing.T) {
	partDir := t.TempDir()
	const known = "KNOWN-CONNECTOR-SECRET"
	dir := DirOf(partDir, "drive")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, secretsFile)
	content := `{"r2": "` + known + `"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	value, held, err := Open(partDir, "drive").loadSecret(t.Context(), "r2")
	if err != nil {
		t.Fatalf("loadSecret = %v", err)
	}
	if held || strings.Contains(string(value), known) {
		t.Fatalf("the old secrets file was read as a secret: held %v, %q", held, value)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != content {
		t.Fatalf("the old secrets file changed: %q, %v", raw, err)
	}
	if _, statErr := os.Stat(filepath.Join(partDir, "drive", secretsFile+".moved")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the old secrets file was moved: %v", statErr)
	}
	secret, err := instanceSecrets{catalog: Open(partDir, "drive"), name: "r2", sole: "secret"}.Secret(t.Context(), "secret")
	if !errors.Is(err, contracts.ErrConnectorSecretMissing) || strings.Contains(secret.String(), known) {
		t.Fatalf("Secret read the old secrets file: %v, %v", secret, err)
	}
}
