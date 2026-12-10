package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckProviderFilesRefusesAForeignFile(t *testing.T) {
	wt := t.TempDir()
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign, ok := errors.AsType[*ForeignFileError](CheckProviderFiles(t.Context(), wt))
	if !ok || foreign.Path != fixtureFile {
		t.Fatalf("CheckProviderFiles = %v, want ForeignFileError for %s", foreign, fixtureFile)
	}
}

func TestCheckProviderFilesRefusesAFileEditedSinceItsGeneration(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	hand, ok := errors.AsType[*HandEditedError](CheckProviderFiles(t.Context(), wt))
	if !ok || hand.Path != fixtureFile {
		t.Fatalf("CheckProviderFiles = %v, want HandEditedError for %s", hand, fixtureFile)
	}
}

func TestCheckProviderFilesRefusesATrackedFile(t *testing.T) {
	wt := t.TempDir()
	runGit(t, wt, "init", "-q")
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, wt, "add", fixtureFile)
	runGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	tracked, ok := errors.AsType[*TrackedFileError](CheckProviderFiles(t.Context(), wt))
	if !ok || tracked.Path != fixtureFile {
		t.Fatalf("CheckProviderFiles = %v, want TrackedFileError for %s", tracked, fixtureFile)
	}
}

func TestCheckProviderFilesAcceptsAWorktreeOfTheRegistry(t *testing.T) {
	wt := t.TempDir()
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a fresh worktree: %v", err)
	}
	if err := (Workspaces{}).Materialize(t.Context(), fixtureAgent(profiledAgent(t, "")), wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a worktree Herrscher generated: %v", err)
	}
}

func TestWritesLeaveNoTemporaryFileBehind(t *testing.T) {
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), fixtureAgent(profiledAgent(t, "")), wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{wt, filepath.Join(wt, ".herrscher")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".tmp") {
				t.Fatalf("temporary file %s left in %s", entry.Name(), dir)
			}
		}
	}
}

func TestIsTrackedFileReportsOnlyTheFilesGitTracks(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	tracked := filepath.Join(dir, "tracked.json")
	untracked := filepath.Join(dir, "untracked.json")
	for _, path := range []string{tracked, untracked} {
		if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "tracked.json")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	outside := filepath.Join(t.TempDir(), "free.json")
	if err := os.WriteFile(outside, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{tracked: true, untracked: false, outside: false} {
		got, err := IsTrackedFile(t.Context(), path)
		if err != nil {
			t.Fatalf("IsTrackedFile(%s): %v", path, err)
		}
		if got != want {
			t.Fatalf("IsTrackedFile(%s) = %v, want %v", path, got, want)
		}
	}
}

func TestAGenerationCutBeforeTheRenameDoesNotMakeTheFileLookEditedByHand(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	cut := errors.New("generation cut before the rename")
	a.resumeTestBreakpoint = func(rel string) error {
		if rel == fixtureFile {
			return cut
		}
		return nil
	}
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); !errors.Is(err, cut) {
		t.Fatalf("Materialize = %v, want the injected cut", err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("the file the cut generation left behind was taken for edited by hand: %v", err)
	}
	a.resumeTestBreakpoint = nil
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatalf("the generation after the cut: %v", err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a worktree the retried generation wrote: %v", err)
	}
}

func TestCheckProviderFilesAcceptsTheFileOfAPendingFootprint(t *testing.T) {
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), fixtureAgent(profiledAgent(t, "")), wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	recordedRaw, err := os.ReadFile(filepath.Join(wt, footprintFile))
	if err != nil {
		t.Fatal(err)
	}
	recorded := newFootprints()
	if err = json.Unmarshal(recordedRaw, &recorded); err != nil {
		t.Fatal(err)
	}
	next := []byte(`{"mcpServers":{"pending":{"command":"pending-bin"}}}`)
	recorded.Pending[fixtureFile] = footprintOf(next)
	raw, err := json.Marshal(recorded)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, footprintFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), next, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a file that matches the pending footprint was refused: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, fixtureFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if hand, ok := errors.AsType[*HandEditedError](CheckProviderFiles(t.Context(), wt)); !ok || hand.Path != fixtureFile {
		t.Fatalf("a file matching neither footprint = %v, want HandEditedError", hand)
	}
}
