package host

import (
	"archive/tar"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func declareWorkspaceBackend(t *testing.T) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
	backendfixture.DeclareVendors(&contracts.Default)
}

func newWorkspaceAgent(t *testing.T) agent.Agent {
	t.Helper()
	store := agent.NewStore(t.TempDir())
	a, err := store.Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	a.Backend = backendfixture.Kind
	a.MCPSource = noMCPRegistry()
	return a
}

func TestStagedAgentTarCarriesTheBackendFilesAndTheRemoteWorkspace(t *testing.T) {
	declareWorkspaceBackend(t)
	a := newWorkspaceAgent(t)
	r, err := stageAgentTar(t.Context(), clitext.NewMessages(), agent.Workspaces{}, a, "/srv/work/proj/.herrscher-sessions/inst/s1", "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	seen := readTarMembers(t, r)
	assertNoUnsafeMembers(t, seen)
	raw, ok := seen[backendfixture.WorkspaceFile]
	if !ok {
		t.Fatalf("the tar is missing %s (has %v)", backendfixture.WorkspaceFile, keysOf(seen))
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(document.Persona, "/srv/work/proj/.herrscher-sessions/inst/s1") {
		t.Fatalf("the persona keeps the token: %q", document.Persona)
	}
	if len(document.Hooks) != 1 || document.Hooks[0].Command[0] != "/far/bin/herrscher" {
		t.Fatalf("the far side's binary did not reach the approval hook: %+v", document.Hooks)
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
	slices.Sort(out)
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
	if err := extractTar(clitext.NewMessages(), strings.NewReader(buf.String()), dir); err == nil {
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
	if err := extractTar(clitext.NewMessages(), strings.NewReader(buf.String()), dst); err == nil {
		t.Fatal("want a refusal for a member that resolves through a symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "victim.txt")); err == nil {
		t.Fatal("the member was written through the symlink, outside the destination")
	}
}
