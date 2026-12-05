package host

import (
	"archive/tar"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestStagedAgentTarCarriesTheFilesAndTheRemotePath(t *testing.T) {
	store := agent.NewStore(t.TempDir())
	a, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = noMCPRegistry()
	r, settings, err := stageAgentTar(newHostMessages(), a, "/srv/work/proj/.herrscher-sessions/inst/s1", "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	seen := readTarMembers(t, r)
	assertStagedAgentFiles(t, seen)
	assertNoUnsafeMembers(t, seen)
	if !strings.Contains(string(settings), "'/far/bin/herrscher' approve hook") {
		t.Fatalf("the far side's binary did not reach the settings payload: %q", settings)
	}
}

func TestStagedAgentRefusesAManagedKeyTheRemoteFileSetsByHand(t *testing.T) {
	store := agent.NewStore(t.TempDir())
	a, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.MCPSource = noMCPRegistry()
	wt := t.TempDir()
	if err = os.MkdirAll(filepath.Join(wt, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	const handSet = `{"permissions":{"defaultMode":"plan"}}`
	settingsPath := filepath.Join(wt, ".claude", "settings.json")
	if err = os.WriteFile(settingsPath, []byte(handSet), 0o644); err != nil {
		t.Fatal(err)
	}
	_, settings, err := stageAgentTar(newHostMessages(), a, wt, "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	applyErr := agent.ApplyStagedAgent(t.Context(), wt, settings)
	keyErr, ok := errors.AsType[*agent.SettingsKeyError](applyErr)
	if !ok {
		t.Fatalf("ApplyStagedAgent = %v, want a SettingsKeyError", applyErr)
	}
	if keyErr.Key != "permissions.defaultMode" {
		t.Fatalf("refused key = %q, want permissions.defaultMode", keyErr.Key)
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != handSet {
		t.Fatalf("the refused settings file changed to %s", raw)
	}
}

func readTarMembers(t *testing.T, r io.Reader) map[string]string {
	t.Helper()
	seen := make(map[string]string)
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return seen
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		buf, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		seen[h.Name] = string(buf)
	}
}

func assertStagedAgentFiles(t *testing.T, seen map[string]string) {
	t.Helper()
	for _, want := range []string{"AGENTS.md", ".claude/CLAUDE.md", ".mcp.json", ".codex/config.toml"} {
		if _, ok := seen[want]; !ok {
			t.Errorf("the tar is missing %s (has %v)", want, keysOf(seen))
		}
	}
	for _, kept := range agent.StagedAgentFiles() {
		if _, ok := seen[kept]; ok {
			t.Errorf("the tar carries %s, which the settings payload applies instead", kept)
		}
	}
	if !strings.Contains(seen["AGENTS.md"], "/srv/work/proj/.herrscher-sessions/inst/s1") {
		t.Fatalf("the remote path did not reach the tar: %q", seen["AGENTS.md"])
	}
}

func assertNoUnsafeMembers(t *testing.T, seen map[string]string) {
	t.Helper()
	for name := range seen {
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			t.Fatalf("unsafe tar member %q", name)
		}
	}
}

func keysOf(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestExtractTarRefusesAnEscapingMember(t *testing.T) {
	dir := t.TempDir()
	var buf strings.Builder
	tw := tar.NewWriter(&buf)
	hdr := &tar.Header{Name: "../escaped", Mode: 0o644, Size: 3, Typeflag: tar.TypeReg}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extractTar(newHostMessages(), strings.NewReader(buf.String()), dir); err == nil {
		t.Fatal("want a refusal")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escaped")); err == nil {
		t.Fatal("the member escaped the destination")
	}
}

func TestExtractTarRefusesAWriteThroughASymlinkInTheDestination(t *testing.T) {
	dst := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dst, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	var buf strings.Builder
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "link/victim.txt", Mode: 0o644, Size: 3, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extractTar(newHostMessages(), strings.NewReader(buf.String()), dst); err == nil {
		t.Fatal("want a refusal for a member that resolves through a symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "victim.txt")); err == nil {
		t.Fatal("the member was written through the symlink, outside the destination")
	}
}
