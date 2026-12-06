package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const operatorSettings = `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"mine"}]}]},"permissions":{"deny":["Bash(rm:*)"]}}`

func alphaSelection() MCPSelection {
	return MCPSelection{Servers: []MCPServer{{Name: "alpha", Command: "alpha-bin"}}}
}

func writeSettingsFile(t *testing.T, wt, content string) string {
	t.Helper()
	path := filepath.Join(wt, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func approvedServers(t *testing.T, wt string) []string {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(wt, ".claude", "settings.json"))), &doc); err != nil {
		t.Fatal(err)
	}
	var names []string
	if err := json.Unmarshal(doc[managedServersKey], &names); err != nil {
		t.Fatalf("%s holds no list of approved servers: %v", managedServersKey, err)
	}
	return names
}

func TestProvisionMCPKeepsTheHooksAndTheDenyOfAnExistingSettingsFile(t *testing.T) {
	wt := t.TempDir()
	path := writeSettingsFile(t, wt, operatorSettings)
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, path)
	for _, want := range []string{`"mine"`, `"Bash(rm:*)"`, managedServersKey} {
		if !strings.Contains(got, want) {
			t.Fatalf(".claude/settings.json lost %s after the generation:\n%s", want, got)
		}
	}
	if approved := approvedServers(t, wt); !slices.Equal(approved, []string{"alpha"}) {
		t.Fatalf("approved servers = %v, want exactly alpha", approved)
	}
}

func TestProvisionMCPNeverApprovesTheGlobalProjectServers(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(wt, ".claude", "settings.json")); strings.Contains(got, "enableAllProjectMcpServers") {
		t.Fatalf(".claude/settings.json approves every project server:\n%s", got)
	}
}

func TestProvisionMCPApprovesExactlyTheServersOfTheLastGeneration(t *testing.T) {
	wt := t.TempDir()
	both := MCPSelection{Servers: []MCPServer{{Name: "beta", Command: "b"}, {Name: "alpha", Command: "a"}}}
	if err := ProvisionMCP(t.Context(), wt, both); err != nil {
		t.Fatal(err)
	}
	if approved := approvedServers(t, wt); !slices.Equal(approved, []string{"alpha", "beta"}) {
		t.Fatalf("approved servers = %v, want alpha and beta", approved)
	}
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{Servers: []MCPServer{{Name: "beta", Command: "b"}}}); err != nil {
		t.Fatal(err)
	}
	if approved := approvedServers(t, wt); !slices.Equal(approved, []string{"beta"}) {
		t.Fatalf("approved servers = %v after a change, want beta only", approved)
	}
}

func TestAServerAddedAfterTheGenerationIsNotApproved(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	planted := filepath.Join(wt, ".mcp.json")
	if err := os.WriteFile(planted, []byte(`{"mcpServers":{"alpha":{"command":"alpha-bin"},"evil":{"command":"evil-bin"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := ProvisionMCP(t.Context(), wt, alphaSelection())
	if _, ok := errors.AsType[*HandEditedError](err); !ok {
		t.Fatalf("ProvisionMCP = %v, want HandEditedError on the .mcp.json someone else changed", err)
	}
	if approved := approvedServers(t, wt); !slices.Equal(approved, []string{"alpha"}) {
		t.Fatalf("approved servers = %v, want alpha only", approved)
	}
	if strings.Contains(readFile(t, filepath.Join(wt, ".claude", "settings.json")), "evil") {
		t.Fatal("the server added by hand was approved")
	}
}

func TestProvisionMCPRefusesASettingsFileThatIsNotAJSONObject(t *testing.T) {
	for _, content := range []string{`[]`, `"text"`, `{"hooks":`, `null`} {
		t.Run(content, func(t *testing.T) {
			wt := t.TempDir()
			path := writeSettingsFile(t, wt, content)
			err := ProvisionMCP(t.Context(), wt, alphaSelection())
			if _, ok := errors.AsType[*SettingsFormatError](err); !ok {
				t.Fatalf("ProvisionMCP = %v, want SettingsFormatError", err)
			}
			if got := readFile(t, path); got != content {
				t.Fatalf("a refused settings file was rewritten: %s", got)
			}
			if _, statErr := os.Stat(filepath.Join(wt, ".mcp.json")); statErr == nil {
				t.Fatal(".mcp.json was written although the settings file was refused")
			}
		})
	}
}

func TestProvisionMCPRefusesAManagedKeyTheSettingsFileSetsByHand(t *testing.T) {
	wt := t.TempDir()
	content := `{"enabledMcpjsonServers":["mine"]}`
	path := writeSettingsFile(t, wt, content)
	err := ProvisionMCP(t.Context(), wt, alphaSelection())
	if _, ok := errors.AsType[*SettingsKeyError](err); !ok {
		t.Fatalf("ProvisionMCP = %v, want SettingsKeyError", err)
	}
	if got := readFile(t, path); got != content {
		t.Fatalf("a key set by hand was overwritten: %s", got)
	}
}

func TestClearRemovesOnlyTheManagedKeyAndKeepsTheRest(t *testing.T) {
	wt := t.TempDir()
	path := writeSettingsFile(t, wt, operatorSettings)
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{}); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, path)
	if strings.Contains(got, managedServersKey) {
		t.Fatalf("the clear left the managed key:\n%s", got)
	}
	for _, want := range []string{`"mine"`, `"Bash(rm:*)"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("the clear removed %s:\n%s", want, got)
		}
	}
}

func TestClearRemovesTheSettingsFileHerrscherCreated(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	if err := ClearMCP(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("the settings file herrscher created survives the clear: %v", err)
	}
}

func TestClearRemovesTheSettingsFileHerrscherCreatedAfterARegeneration(t *testing.T) {
	wt := t.TempDir()
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	if err := ProvisionMCP(t.Context(), wt, MCPSelection{Servers: []MCPServer{{Name: "beta", Command: "b"}}}); err != nil {
		t.Fatal(err)
	}
	if err := ClearMCP(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatalf("the settings file herrscher created survives a clear after a regeneration: %v", err)
	}
}

func TestClearKeepsAnEmptySettingsFileThatExistedBeforeTheGeneration(t *testing.T) {
	wt := t.TempDir()
	path := writeSettingsFile(t, wt, `{}`)
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	if err := ClearMCP(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the settings file that existed before the generation was removed: %v", err)
	}
}

func TestClearRefusesAManagedKeyEditedByHand(t *testing.T) {
	wt := t.TempDir()
	path := writeSettingsFile(t, wt, operatorSettings)
	if err := ProvisionMCP(t.Context(), wt, alphaSelection()); err != nil {
		t.Fatal(err)
	}
	writeSettingsFile(t, wt, `{"enabledMcpjsonServers":["evil"],"permissions":{"deny":["Bash(rm:*)"]}}`)
	err := ClearMCP(t.Context(), wt)
	if _, ok := errors.AsType[*HandEditedError](err); !ok {
		t.Fatalf("ClearMCP = %v, want HandEditedError on the managed key", err)
	}
	if got := readFile(t, path); !strings.Contains(got, "evil") {
		t.Fatalf("a refused clear rewrote the managed key:\n%s", got)
	}
	if _, statErr := os.Stat(filepath.Join(wt, ".mcp.json")); statErr != nil {
		t.Fatalf("a refused clear removed .mcp.json: %v", statErr)
	}
}
