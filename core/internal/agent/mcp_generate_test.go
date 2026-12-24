package agent

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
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
