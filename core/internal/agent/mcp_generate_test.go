package agent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestMaterializeRefusesAProviderFileTrackedByGit(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	runGit(t, wt, "init", "-q")
	tracked := []byte(`{"mcpServers":{"committed":{"command":"x"}}}`)
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), tracked, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, wt, "add", fixtureFile)
	runGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin)
	tracked404, ok := errors.AsType[*TrackedFileError](err)
	if !ok || tracked404.Path != fixtureFile {
		t.Fatalf("Materialize = %v, want TrackedFileError for the tracked provider file", err)
	}
	if got := readFile(t, filepath.Join(wt, fixtureFile)); got != string(tracked) {
		t.Fatalf("the tracked file was rewritten: %s", got)
	}
}

func TestMaterializeRefusesAFileEditedByHandSinceTheLastGeneration(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(wt, fixtureFile)
	if err := os.WriteFile(edited, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin)
	hand, ok := errors.AsType[*HandEditedError](err)
	if !ok || hand.Path != fixtureFile {
		t.Fatalf("Materialize = %v, want HandEditedError for the provider file", err)
	}
	if got := readFile(t, edited); got != `{"mcpServers":{}}` {
		t.Fatalf("the hand edit was overwritten: %s", got)
	}
}

func TestMaterializeRegeneratesAFileNoOneEdited(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatalf("a second generation of untouched files must succeed: %v", err)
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
	ensureFixtureDeclared()
	wt := t.TempDir()
	selection := MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}
	if err := (Workspaces{}).ProvisionMCP(t.Context(), SessionWorkspace{Worktree: wt, Kind: backendfixture.Kind, Selection: selection}); err != nil {
		t.Fatal(err)
	}
	document, err := os.ReadFile(filepath.Join(wt, fixtureFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := serverNames(t, document); !slices.Equal(got, []string{"alpha", SelfToolsServer}) {
		t.Fatalf("%s serves %v, want alpha and the self tools", fixtureFile, got)
	}
}
