package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

func TestStageAgentWritesNothingToTheStagingDirectory(t *testing.T) {
	a := profiledAgent(t, "")
	dst := t.TempDir()
	before, err := os.Lstat(dst)
	if err != nil {
		t.Fatal(err)
	}

	files, err := (Workspaces{}).Stage(t.Context(), a, t.TempDir(), testHerrscherBin)
	if err != nil {
		t.Fatal(err)
	}

	after, err := os.Lstat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("the staging directory was replaced during StageAgent")
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("StageAgent left %d entries in the staging directory", len(entries))
	}
	if _, inMemory := files[fixtureFile]; !inMemory {
		t.Fatalf("StageAgent returned no in-memory content for %s", fixtureFile)
	}
}

func TestStageAgentReturnsTheWorkspaceOfTheWorktree(t *testing.T) {
	a := profiledAgent(t, "")
	worktree := t.TempDir()
	files, err := (Workspaces{}).Stage(t.Context(), a, worktree, testHerrscherBin)
	if err != nil {
		t.Fatal(err)
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal(files[fixtureFile], &document); err != nil {
		t.Fatalf("staged %s is not a workspace document: %v", fixtureFile, err)
	}
	if document.Persona != "PERSONA" {
		t.Fatalf("staged persona = %q, want the agent soul", document.Persona)
	}
	if _, statErr := os.Stat(filepath.Join(worktree, fixtureFile)); statErr == nil {
		t.Fatalf("StageAgent wrote %s into the worktree", fixtureFile)
	}
}
