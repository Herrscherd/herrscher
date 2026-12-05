package agent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMaterializeWritesTheCursorConfigFromTheRegistry(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "remote", URL: "https://mcp.example.test/sse", Type: "sse"}, MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	cursor, err := os.ReadFile(filepath.Join(wt, ".cursor", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cursor), `"type"`) || !strings.Contains(string(cursor), `"url": "https://mcp.example.test/sse"`) {
		t.Fatalf(".cursor/mcp.json must carry the URL and no type field:\n%s", cursor)
	}
}

func TestMaterializeRefusesAProviderFileTrackedByGit(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	runGit(t, wt, "init", "-q")
	if err := os.MkdirAll(filepath.Join(wt, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	if err := os.WriteFile(filepath.Join(wt, ".cursor", "mcp.json"), tracked, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, wt, "add", ".cursor/mcp.json")
	runGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	err := a.Materialize(t.Context(), wt)
	tracked404, ok := errors.AsType[*TrackedFileError](err)
	if !ok || tracked404.Path != ".cursor/mcp.json" {
		t.Fatalf("Materialize = %v, want TrackedFileError for .cursor/mcp.json", err)
	}
	if got := readFile(t, filepath.Join(wt, ".cursor", "mcp.json")); got != string(tracked) {
		t.Fatalf("the tracked file was rewritten: %s", got)
	}
}

func TestMaterializeRefusesAFileEditedByHandSinceTheLastGeneration(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(wt, ".cursor", "mcp.json")
	if err := os.WriteFile(edited, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := a.Materialize(t.Context(), wt)
	hand, ok := errors.AsType[*HandEditedError](err)
	if !ok || hand.Path != ".cursor/mcp.json" {
		t.Fatalf("Materialize = %v, want HandEditedError for .cursor/mcp.json", err)
	}
	if got := readFile(t, edited); got != `{"mcpServers":{}}` {
		t.Fatalf("the hand edit was overwritten: %s", got)
	}
}

func TestMaterializeRegeneratesAFileNoOneEdited(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatalf("a second generation of untouched files must succeed: %v", err)
	}
}

func TestMaterializeRefusesATransportCodexCannotRun(t *testing.T) {
	a := profiledAgent(t, "")
	a.Backend = backendCodex
	a.MCPSource = sourceOf(MCPServer{Name: "remote", URL: "https://mcp.example.test", Type: "http"})
	wt := t.TempDir()
	err := a.Materialize(t.Context(), wt)
	unsupported, ok := errors.AsType[*UnsupportedMCPTransportError](err)
	if !ok || unsupported.Provider != "Codex" || unsupported.Server != "remote" || unsupported.Transport != "http" {
		t.Fatalf("Materialize = %v, want UnsupportedMCPTransportError for Codex", err)
	}
	if !errors.Is(err, ErrUnsupportedMCPTransport) {
		t.Fatalf("the typed error must wrap ErrUnsupportedMCPTransport: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(wt, ".mcp.json")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf(".mcp.json written despite the transport refusal: %v", statErr)
	}
}

func TestMaterializeKeepsNonStdioServersOutOfTheCodexFileOfAnotherBackend(t *testing.T) {
	a := profiledAgent(t, "")
	a.MCPSource = sourceOf(MCPServer{Name: "remote", URL: "https://mcp.example.test", Type: "http"}, MCPServer{Name: "alpha", Command: "alpha-bin"})
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatalf("a non-Codex agent must not be blocked by a remote server: %v", err)
	}
	codex, err := os.ReadFile(filepath.Join(wt, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(codex), "remote") || !strings.Contains(string(codex), "alpha") {
		t.Fatalf(".codex/config.toml must hold the stdio server only:\n%s", codex)
	}
}

func TestValidMCPName(t *testing.T) {
	cases := map[string]bool{
		"docs":                        true,
		"docs-2_b":                    true,
		"9lives":                      true,
		"":                            false,
		"-docs":                       false,
		"_docs":                       false,
		"my.server":                   false,
		"with space":                  false,
		"slash/name":                  false,
		"ünïcode":                     false,
		"a" + strings.Repeat("b", 32): false,
		"a" + strings.Repeat("b", 31): true,
	}
	for name, want := range cases {
		if got := ValidMCPName(name); got != want {
			t.Errorf("ValidMCPName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestCheckMCPEnvKeyRefusesEachBadName(t *testing.T) {
	cases := []struct {
		name   string
		key    string
		reason MCPEnvKeyReason
	}{
		{name: "empty", key: "", reason: MCPEnvKeyEmpty},
		{name: "equal sign", key: "A=B", reason: MCPEnvKeyEquals},
		{name: "NUL", key: "A\x00B", reason: MCPEnvKeyNUL},
		{name: "line feed", key: "A\nB", reason: MCPEnvKeyNewline},
		{name: "carriage return", key: "A\rB", reason: MCPEnvKeyNewline},
		{name: "space the vault refuses", key: "A B", reason: MCPEnvKeyVault},
		{name: "too long for a vault name", key: strings.Repeat("K", 60), reason: MCPEnvKeyVault},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckMCPEnvKey("docs", tc.key)
			keyErr, ok := errors.AsType[*InvalidMCPEnvKeyError](err)
			if !ok || keyErr.Reason != tc.reason {
				t.Fatalf("CheckMCPEnvKey = %v, want reason %q", err, tc.reason)
			}
		})
	}
	if err := CheckMCPEnvKey("docs", "API_TOKEN"); err != nil {
		t.Fatalf("a plain name must pass: %v", err)
	}
}

func TestParseMCPServersRefusesAnInvalidNameOrEnvKey(t *testing.T) {
	if _, err := ParseMCPServers([]byte(`{"mcpServers":{"my.server":{"command":"x"}}}`)); !errors.Is(err, error(&InvalidMCPNameError{Name: "my.server"})) {
		if _, ok := errors.AsType[*InvalidMCPNameError](err); !ok {
			t.Fatalf("ParseMCPServers = %v, want InvalidMCPNameError", err)
		}
	}
	_, err := ParseMCPServers([]byte(`{"mcpServers":{"docs":{"command":"x","env":{"A=B":"v"}}}}`))
	if _, ok := errors.AsType[*InvalidMCPEnvKeyError](err); !ok {
		t.Fatalf("ParseMCPServers = %v, want InvalidMCPEnvKeyError", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestProvisionMCPWritesTheProviderFilesOfAnAgentlessWorktree(t *testing.T) {
	wt := t.TempDir()
	selection := MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}
	if err := ProvisionMCP(t.Context(), wt, selection); err != nil {
		t.Fatal(err)
	}
	document, err := os.ReadFile(filepath.Join(wt, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := serverNames(t, document); !slices.Equal(got, []string{"alpha"}) {
		t.Fatalf(".mcp.json serves %v, want only alpha", got)
	}
}

func TestProvisionMCPWithoutServersClearsTheFilesItWrote(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}); err != nil {
		t.Fatal(err)
	}
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range append(providerRels(), footprintFile) {
		if _, err := os.Stat(filepath.Join(wt, rel)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s survives an empty selection: %v", rel, err)
		}
	}
}

func TestClearMCPKeepsEveryFileWhenOneWasEditedByHand(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(wt, ".cursor", "mcp.json")
	if err := os.WriteFile(edited, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := ClearMCP(t.Context(), wt)
	if _, ok := errors.AsType[*HandEditedError](err); !ok {
		t.Fatalf("ClearMCP = %v, want HandEditedError", err)
	}
	if _, statErr := os.Stat(filepath.Join(wt, ".mcp.json")); statErr != nil {
		t.Fatalf("a refused clear removed .mcp.json: %v", statErr)
	}
}

func TestClearMCPKeepsAFileHerrscherDidNotWrite(t *testing.T) {
	wt := t.TempDir()
	foreign := filepath.Join(wt, ".mcp.json")
	if err := os.WriteFile(foreign, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := ClearMCP(t.Context(), wt)
	if _, ok := errors.AsType[*ForeignFileError](err); !ok {
		t.Fatalf("ClearMCP = %v, want ForeignFileError", err)
	}
	if got := readFile(t, foreign); got != `{"mcpServers":{}}` {
		t.Fatalf("a file Herrscher did not write was changed: %s", got)
	}
}

func TestProvisionMCPWritesTheAutoApprovalSettingOfAnAgentlessWorktree(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(wt, ".claude", "settings.json")); !strings.Contains(got, `"enableAllProjectMcpServers": true`) {
		t.Fatalf(".claude/settings.json of an agentless worktree = %s, want the auto approval of its project servers", got)
	}
}

func TestProvisionMCPIntoStagesTheFilesTheWorktreeNeeds(t *testing.T) {
	dst := t.TempDir()
	selection := MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}
	if err := ProvisionMCPInto(dst, "/srv/work/session", selection); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{".mcp.json", ".claude/settings.json", footprintFile} {
		if _, err := os.Stat(filepath.Join(dst, rel)); err != nil {
			t.Fatalf("the stage misses %s: %v", rel, err)
		}
	}
	if got := readFile(t, filepath.Join(dst, ".mcp.json")); !strings.Contains(got, "alpha-bin") {
		t.Fatalf("the staged .mcp.json misses the server: %s", got)
	}
}
