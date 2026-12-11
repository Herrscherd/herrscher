package host

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestMCPImportLocalizesAPayloadParseErrorWithoutEchoingIt(t *testing.T) {
	const from = "servers.json"
	raw := []byte(`{"mcpServers":{"s":{"command":"x","env":{"TOKEN":"abc"}}}}Q`)
	_, err := parseMCPImport(from, raw)
	if err == nil {
		t.Fatal("a file that is not JSON was accepted")
	}
	registry := mcpRegistry{cliMessages: clitext.NewMessages(), lang: testLanguage()}
	failure := registry.importParseFailure(err, from).Error()
	for _, marker := range []string{"Q", "TOKEN", "abc"} {
		if strings.Contains(failure, marker) {
			t.Fatalf("the import error quotes %q from the file: %v", marker, failure)
		}
	}
	if !strings.Contains(failure, "byte") && !strings.Contains(failure, "octet") {
		t.Fatalf("the import error does not name where the file broke: %v", failure)
	}
	if strings.Contains(failure, "invalid JSON payload") {
		t.Fatalf("the import error is the developer text, not the catalog message: %v", failure)
	}
}

func TestMCPImportReadsAFileInTheFormatABackendDeclares(t *testing.T) {
	const document = `{"mcpServers":{"docs":{"command":"docs-mcp"}}}`
	servers, err := parseMCPImport("servers"+backendfixture.MCPConfigExtension, []byte("header\n"+document))
	if err != nil || len(servers) != 1 || servers[0].Name != "docs" || servers[0].Command != "docs-mcp" {
		t.Fatalf("parseMCPImport = %+v, %v; want the docs server", servers, err)
	}
	if _, err := parseMCPImport("servers.json", []byte("header\n"+document)); err == nil {
		t.Fatal("a file outside the declared format was decoded as one")
	}
}
