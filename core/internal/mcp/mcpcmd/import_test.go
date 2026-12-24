package mcpcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func writtenImport(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMCPImportLocalizesAPayloadParseErrorWithoutEchoingIt(t *testing.T) {
	desk := newDesk(t, setup{})
	_, err := desk.run(t, "import", args{"from": writtenImport(t, "servers.json", `{"mcpServers":{"s":{"command":"x","env":{"TOKEN":"abc"}}}}Q`)})
	if err == nil {
		t.Fatal("a file that is not JSON was accepted")
	}
	for _, marker := range []string{"Q", "TOKEN", "abc"} {
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("the import error quotes %q from the file: %v", marker, err)
		}
	}
	if !strings.Contains(err.Error(), "byte") {
		t.Fatalf("the import error does not name where the file broke: %v", err)
	}
	if strings.Contains(err.Error(), "invalid JSON payload") {
		t.Fatalf("the import error is the developer text, not the catalog message: %v", err)
	}
}

func TestMCPImportReadsAFileInTheFormatABackendDeclares(t *testing.T) {
	const document = "header\n" + `{"mcpServers":{"docs":{"command":"docs-mcp"}}}`
	desk := newDesk(t, setup{})
	if _, err := desk.run(t, "import", args{"from": writtenImport(t, "servers.json", document)}); err == nil {
		t.Fatal("a file outside the declared format was decoded as one")
	}
	if _, err := desk.run(t, "import", args{"from": writtenImport(t, "servers"+backendfixture.MCPConfigExtension, document)}); err != nil {
		t.Fatal(err)
	}
	if got, ok := desk.store.FindMCPServer("docs"); !ok || got.Command != "docs-mcp" {
		t.Fatalf("server = %+v, want docs imported from the declared format", got)
	}
}
