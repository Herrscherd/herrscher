package shipment_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
)

func TestUnpackRefusesAProviderFileWithoutAFootprintBeforeExtracting(t *testing.T) {
	dst := t.TempDir()
	const hand = `{"mcpServers":{"mine":{"command":"x"}}}`
	if err := os.WriteFile(filepath.Join(dst, ".mcp.json"), []byte(hand), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, archiveMember{".mcp.json", `{"mcpServers":{}}`}, archiveMember{"AGENTS.md", "soul"})
	err := shipment.Unpack(t.Context(), dst, archive)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != ".mcp.json" {
		t.Fatalf("plain materialize over a file Herrscher never wrote = %v, want ForeignFileError for .mcp.json", err)
	}
	if got := readFile(t, filepath.Join(dst, ".mcp.json")); got != hand {
		t.Fatalf("the file Herrscher never wrote was overwritten: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dst, backendfixture.WorkspaceFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the archive was extracted despite the refusal: %v", err)
	}
}

func TestUnpackRecordsTheProviderFilesItExtracted(t *testing.T) {
	dst := t.TempDir()
	archive := archiveOf(t, archiveMember{".mcp.json", `{"mcpServers":{"docs":{"command":"docs-bin"}}}`})
	if err := shipment.Unpack(t.Context(), dst, archive); err != nil {
		t.Fatal(err)
	}
	if err := agent.CheckProviderFiles(t.Context(), dst); err != nil {
		t.Fatalf("the freshly extracted provider file is refused: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dst, ".mcp.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := errors.AsType[*agent.HandEditedError](agent.CheckProviderFiles(t.Context(), dst)); !ok {
		t.Fatal("a hand edit of the extracted provider file was not detected: the footprint does not name it")
	}
}

func TestUnpackRecordsNothingWhenExtractionFailsMidway(t *testing.T) {
	dst := t.TempDir()
	archive := archiveOf(t, archiveMember{".mcp.json", `{"mcpServers":{}}`}, archiveMember{"../escape", "bad"})
	if err := shipment.Unpack(t.Context(), dst, archive); err == nil {
		t.Fatal("an archive with an escaping member was accepted")
	}
	err := agent.CheckProviderFiles(t.Context(), dst)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != ".mcp.json" {
		t.Fatalf("the partly extracted provider file = %v, want ForeignFileError: nothing was recorded for it", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".herrscher", "mcp-footprint.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a footprint names files of a failed extraction: %v", err)
	}
}

func TestUnpackMergesTheSettingsTheRepositoryHolds(t *testing.T) {
	dst := t.TempDir()
	held := filepath.Join(dst, ".banyan", "settings.json")
	if err := os.MkdirAll(filepath.Dir(held), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(held, []byte(`{"permissions":{"deny":["Bash(rm:*)"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, archiveMember{".banyan/settings.json", `{"permissions":{"allow":["Read"]}}`}, archiveMember{backendfixture.WorkspaceFile, "{}"})
	if err := shipment.Unpack(t.Context(), dst, archive); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, held)
	for _, want := range []string{`"Bash(rm:*)"`, `"Read"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("settings lack %s:\n%s", want, got)
		}
	}
	if err := agent.CheckProviderFiles(t.Context(), dst); err != nil {
		t.Fatalf("the worktree is refused after its materialization: %v", err)
	}
}

func TestUnpackExtractsNothingWhenTheSettingsConflict(t *testing.T) {
	dst := t.TempDir()
	held := filepath.Join(dst, ".banyan", "settings.json")
	if err := os.MkdirAll(filepath.Dir(held), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(held, []byte(`{"model":"repo"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, archiveMember{backendfixture.WorkspaceFile, "{}"}, archiveMember{".banyan/settings.json", `{"model":"ours"}`})
	err := shipment.Unpack(t.Context(), dst, archive)
	if _, ok := errors.AsType[*agent.SettingsKeyError](err); !ok {
		t.Fatalf("materialize = %v, want SettingsKeyError", err)
	}
	if _, statErr := os.Stat(filepath.Join(dst, backendfixture.WorkspaceFile)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the archive was extracted despite the conflict: %v", statErr)
	}
}

func TestUnpackingAnAgentRefusesAProviderFileTheRepositoryTracks(t *testing.T) {
	dst := gitenvtest.NewRepo(t, "main")
	const committed = `{"mcpServers":{"committed":{"command":"x"}}}`
	if err := os.WriteFile(filepath.Join(dst, backendfixture.WorkspaceFile), []byte(committed), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, dst, "add", backendfixture.WorkspaceFile)
	gitenvtest.Git(t, dst, "commit", "-q", "-m", "track")
	err := unpackAgent(t, dst)
	if tracked, ok := errors.AsType[*agent.TrackedFileError](err); !ok || tracked.Path != backendfixture.WorkspaceFile {
		t.Fatalf("remote materialize over a tracked file = %v, want TrackedFileError for .mcp.json", err)
	}
	if got := readFile(t, filepath.Join(dst, backendfixture.WorkspaceFile)); got != committed {
		t.Fatalf("the tracked file was rewritten: %s", got)
	}
}

func TestUnpackingAnAgentRefusesAFileWithoutAFootprint(t *testing.T) {
	dst := t.TempDir()
	const hand = `{"mcpServers":{"mine":{"command":"x"}}}`
	if err := os.WriteFile(filepath.Join(dst, backendfixture.WorkspaceFile), []byte(hand), 0o600); err != nil {
		t.Fatal(err)
	}
	err := unpackAgent(t, dst)
	if foreign, ok := errors.AsType[*agent.ForeignFileError](err); !ok || foreign.Path != backendfixture.WorkspaceFile {
		t.Fatalf("remote materialize over a file Herrscher never wrote = %v, want ForeignFileError for .mcp.json", err)
	}
	if got := readFile(t, filepath.Join(dst, backendfixture.WorkspaceFile)); got != hand {
		t.Fatalf("the file Herrscher never wrote was overwritten: %s", got)
	}
}
