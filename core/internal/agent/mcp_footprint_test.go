package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCheckProviderFilesRefusesAForeignFile(t *testing.T) {
	wt := t.TempDir()
	if err := os.WriteFile(filepath.Join(wt, claudeMCPFile), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	foreign, ok := errors.AsType[*ForeignFileError](CheckProviderFiles(t.Context(), wt))
	if !ok || foreign.Path != claudeMCPFile {
		t.Fatalf("CheckProviderFiles = %v, want ForeignFileError for %s", foreign, claudeMCPFile)
	}
}

func TestCheckProviderFilesRefusesAFileEditedSinceItsGeneration(t *testing.T) {
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, cursorMCPFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	hand, ok := errors.AsType[*HandEditedError](CheckProviderFiles(t.Context(), wt))
	if !ok || hand.Path != cursorMCPFile {
		t.Fatalf("CheckProviderFiles = %v, want HandEditedError for %s", hand, cursorMCPFile)
	}
}

func TestCheckProviderFilesRefusesATrackedFile(t *testing.T) {
	wt := t.TempDir()
	runGit(t, wt, "init", "-q")
	if err := os.WriteFile(filepath.Join(wt, claudeMCPFile), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, wt, "add", claudeMCPFile)
	runGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit", "-q", "-m", "track")
	tracked, ok := errors.AsType[*TrackedFileError](CheckProviderFiles(t.Context(), wt))
	if !ok || tracked.Path != claudeMCPFile {
		t.Fatalf("CheckProviderFiles = %v, want TrackedFileError for %s", tracked, claudeMCPFile)
	}
}

func TestCheckProviderFilesAcceptsAWorktreeOfTheRegistry(t *testing.T) {
	wt := t.TempDir()
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a fresh worktree: %v", err)
	}
	if err := profiledAgent(t, "").Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a worktree Herrscher generated: %v", err)
	}
}

func TestGenerationRecordsEachFileRightAfterItsWrite(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a read-only directory is enforced by unix permissions only, and root writes anywhere")
	}
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	cursorDir := filepath.Join(wt, ".cursor")
	if err := os.Chmod(cursorDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(cursorDir, 0o755); err != nil {
			t.Error(err)
		}
	})
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	if err := a.Materialize(t.Context(), wt); err == nil {
		t.Fatal("a generation into a read-only directory must fail")
	}
	if err := os.Chmod(cursorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatalf("the generation after a failed one declared a file edited by hand: %v", err)
	}
}

func TestAFailedGenerationKeepsTheFootprintOfTheFileItKept(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a read-only directory is enforced by unix permissions only, and root writes anywhere")
	}
	a := profiledAgent(t, "")
	wt := t.TempDir()
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	cursorDir := filepath.Join(wt, ".cursor")
	if err := os.Chmod(cursorDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(cursorDir, 0o755); err != nil {
			t.Error(err)
		}
	})
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	if err := a.Materialize(t.Context(), wt); err == nil {
		t.Fatal("a generation into a read-only directory must fail")
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("the file the failed generation kept no longer matches its footprint: %v", err)
	}
}

func TestWritesLeaveNoTemporaryFileBehind(t *testing.T) {
	wt := t.TempDir()
	if err := profiledAgent(t, "").Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{wt, filepath.Join(wt, ".cursor"), filepath.Join(wt, ".herrscher"), filepath.Join(wt, ".claude")} {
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
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	cut := errors.New("generation cut before the rename")
	beforeProviderRename = func(rel string) error {
		if rel == cursorMCPFile {
			return cut
		}
		return nil
	}
	t.Cleanup(func() { beforeProviderRename = func(string) error { return nil } })
	a.MCPSource = sourceOf(MCPServer{Name: "alpha", Command: "alpha-bin"})
	if err := a.Materialize(t.Context(), wt); !errors.Is(err, cut) {
		t.Fatalf("Materialize = %v, want the injected cut", err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("the file the cut generation left behind was taken for edited by hand: %v", err)
	}
	beforeProviderRename = func(string) error { return nil }
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatalf("the generation after the cut: %v", err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a worktree the retried generation wrote: %v", err)
	}
}

func TestCheckProviderFilesAcceptsTheFileOfAPendingFootprint(t *testing.T) {
	wt := t.TempDir()
	if err := profiledAgent(t, "").Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	recordedRaw, err := os.ReadFile(filepath.Join(wt, footprintFile))
	if err != nil {
		t.Fatal(err)
	}
	recorded := newFootprints()
	if err := json.Unmarshal(recordedRaw, &recorded); err != nil {
		t.Fatal(err)
	}
	next := []byte(`{"mcpServers":{"pending":{"command":"pending-bin"}}}`)
	recorded.Pending[cursorMCPFile] = footprintOf(next)
	raw, err := json.Marshal(recorded)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, footprintFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, cursorMCPFile), next, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckProviderFiles(t.Context(), wt); err != nil {
		t.Fatalf("a file that matches the pending footprint was refused: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, cursorMCPFile), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if hand, ok := errors.AsType[*HandEditedError](CheckProviderFiles(t.Context(), wt)); !ok || hand.Path != cursorMCPFile {
		t.Fatalf("a file matching neither footprint = %v, want HandEditedError", hand)
	}
}
