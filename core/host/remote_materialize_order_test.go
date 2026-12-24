package host

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type archiveMember struct {
	name string
	body string
}

func archiveOf(t *testing.T, members ...archiveMember) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	writer := tar.NewWriter(&buf)
	for _, member := range members {
		if err := writer.WriteHeader(&tar.Header{Name: member.name, Mode: 0o600, Size: int64(len(member.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(member.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

func TestMaterializeWorktreeRefusesAProviderFileWithoutAFootprintBeforeExtracting(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	const hand = `{"mcpServers":{"mine":{"command":"x"}}}`
	if err := os.WriteFile(filepath.Join(dst, ".mcp.json"), []byte(hand), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, archiveMember{".mcp.json", `{"mcpServers":{}}`}, archiveMember{"AGENTS.md", "soul"})
	err := materializeWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), i18n.English, dst, archive)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != ".mcp.json" {
		t.Fatalf("plain materialize over a file Herrscher never wrote = %v, want ForeignFileError for .mcp.json", err)
	}
	if got := readHostFile(t, filepath.Join(dst, ".mcp.json")); got != hand {
		t.Fatalf("the file Herrscher never wrote was overwritten: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dst, backendfixture.WorkspaceFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the archive was extracted despite the refusal: %v", err)
	}
}

func TestMaterializeWorktreeRecordsTheProviderFilesItExtracted(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	archive := archiveOf(t, archiveMember{".mcp.json", `{"mcpServers":{"docs":{"command":"docs-bin"}}}`})
	if err := materializeWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), i18n.English, dst, archive); err != nil {
		t.Fatal(err)
	}
	if err := agent.CheckProviderFiles(context.Background(), dst); err != nil {
		t.Fatalf("the freshly extracted provider file is refused: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dst, ".mcp.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := errors.AsType[*agent.HandEditedError](agent.CheckProviderFiles(context.Background(), dst)); !ok {
		t.Fatal("a hand edit of the extracted provider file was not detected: the footprint does not name it")
	}
}

func TestMaterializeWorktreeRecordsNothingWhenExtractionFailsMidway(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	archive := archiveOf(t, archiveMember{".mcp.json", `{"mcpServers":{}}`}, archiveMember{"../escape", "bad"})
	if err := materializeWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), i18n.English, dst, archive); err == nil {
		t.Fatal("an archive with an escaping member was accepted")
	}
	err := agent.CheckProviderFiles(context.Background(), dst)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != ".mcp.json" {
		t.Fatalf("the partly extracted provider file = %v, want ForeignFileError: nothing was recorded for it", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".herrscher", "mcp-footprint.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a footprint names files of a failed extraction: %v", err)
	}
}

func TestStagedAgentKeepsTheServerEnvironmentOffTheLocalDisk(t *testing.T) {
	declareWorkspaceBackend(t)
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	const secret = "env-secret-value-7Hq2Lm"
	store := agent.NewStore(t.TempDir())
	a, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.Backend = "banyan"
	a.MCPSource = func() ([]agent.MCPServer, error) {
		return []agent.MCPServer{{Name: "docs", Command: "docs-bin", Env: map[string]string{"TOKEN": secret}}}, nil
	}
	r, err := stageAgentTar(t.Context(), clitext.NewMessages(), agent.Workspaces{}, a, "/srv/work/proj", "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	if seen := readTarMembers(t, r); !strings.Contains(seen[backendfixture.WorkspaceFile], secret) {
		t.Fatalf("the archive lost the server's environment value: %q", seen[backendfixture.WorkspaceFile])
	}
	err = filepath.WalkDir(scratch, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if bytes.Contains(raw, []byte(secret)) {
			t.Errorf("the local temporary directory holds the server's environment value in %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMaterializeWorktreeMergesTheSettingsTheRepositoryHolds(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	held := filepath.Join(dst, ".banyan", "settings.json")
	if err := os.MkdirAll(filepath.Dir(held), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(held, []byte(`{"permissions":{"deny":["Bash(rm:*)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, archiveMember{".banyan/settings.json", `{"permissions":{"allow":["Read"]}}`}, archiveMember{backendfixture.WorkspaceFile, "{}"})
	if err := materializeWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), i18n.English, dst, archive); err != nil {
		t.Fatal(err)
	}
	got := readHostFile(t, held)
	for _, want := range []string{`"Bash(rm:*)"`, `"Read"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("settings lack %s:\n%s", want, got)
		}
	}
	if err := agent.CheckProviderFiles(context.Background(), dst); err != nil {
		t.Fatalf("the worktree is refused after its materialization: %v", err)
	}
}

func TestMaterializeWorktreeExtractsNothingWhenTheSettingsConflict(t *testing.T) {
	declareWorkspaceBackend(t)
	dst := t.TempDir()
	held := filepath.Join(dst, ".banyan", "settings.json")
	if err := os.MkdirAll(filepath.Dir(held), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(held, []byte(`{"model":"repo"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, archiveMember{backendfixture.WorkspaceFile, "{}"}, archiveMember{".banyan/settings.json", `{"model":"ours"}`})
	err := materializeWorktree(context.Background(), clitext.NewMessages(), clitext.NewMessages(), i18n.English, dst, archive)
	if _, ok := errors.AsType[*agent.SettingsKeyError](err); !ok {
		t.Fatalf("materialize = %v, want SettingsKeyError", err)
	}
	if _, statErr := os.Stat(filepath.Join(dst, backendfixture.WorkspaceFile)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the archive was extracted despite the conflict: %v", statErr)
	}
}
