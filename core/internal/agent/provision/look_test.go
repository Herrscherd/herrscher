package provision_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const providerRel = ".mcp.json"

func anyKindFile(string) (string, bool) { return providerRel, true }

func worktreeSnapshot(t *testing.T, wt string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(wt, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, readErr := os.ReadFile(path)
		files[path] = string(content)
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestLookFilesReadsTheFileOfAnAgentSessionAsCurrentAfterItsRefresh(t *testing.T) {
	bench := newBench(t, "")
	wt := t.TempDir()
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	looks := bench.desk().LookFiles(t.Context(), anyKindFile)
	if len(looks) != 1 || looks[0].Look.State != agent.FileCurrent || looks[0].Look.Rel != providerRel {
		t.Fatalf("looks = %+v, want one current look of %s", looks, providerRel)
	}
}

func TestLookFilesReportsAFileThatDiffersFromWhatTheSessionWouldWriteWithoutWritingIt(t *testing.T) {
	bench := newBench(t, "")
	wt := t.TempDir()
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, providerRel), []byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := agent.RecordProviderFiles(wt); err != nil {
		t.Fatal(err)
	}
	before := worktreeSnapshot(t, wt)
	looks := bench.desk().LookFiles(t.Context(), anyKindFile)
	if len(looks) != 1 || looks[0].Look.State != agent.FileStale {
		t.Fatalf("looks = %+v, want one stale look", looks)
	}
	after := worktreeSnapshot(t, wt)
	if len(before) != len(after) {
		t.Fatalf("the look changed the worktree: %v became %v", before, after)
	}
	for path, content := range before {
		if after[path] != content {
			t.Fatalf("the look rewrote %s", path)
		}
	}
}

func TestLookFilesIgnoresASessionOnAnotherMachine(t *testing.T) {
	bench := newBench(t, "")
	bench.add(t, state.Session{Name: "remote", Agent: "roblox", Host: "elsewhere", Worktree: t.TempDir()})
	if looks := bench.desk().LookFiles(t.Context(), anyKindFile); len(looks) != 0 {
		t.Fatalf("looks = %+v, want none for a session on another machine", looks)
	}
}

func TestLookFilesLeavesOutAKindWithoutAWorktreeFile(t *testing.T) {
	bench := newBench(t, "")
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Worktree: t.TempDir()})
	none := func(string) (string, bool) { return "", false }
	if looks := bench.desk().LookFiles(t.Context(), none); len(looks) != 0 {
		t.Fatalf("looks = %+v, want none for a backend without a worktree file", looks)
	}
}

func TestLookFilesReportsAFailedFileForASessionOfAnUnknownAgent(t *testing.T) {
	bench := newBench(t, "")
	bench.add(t, state.Session{Name: "s1", Agent: "ghost", Worktree: t.TempDir()})
	looks := bench.desk().LookFiles(t.Context(), anyKindFile)
	if len(looks) != 1 || looks[0].Look.State != agent.FileFailed {
		t.Fatalf("looks = %+v, want one failed look for the unknown agent", looks)
	}
}
