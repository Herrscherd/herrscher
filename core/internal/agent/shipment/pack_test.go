package shipment_test

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
)

func TestPackCarriesTheBackendFilesAndTheRemoteWorkspace(t *testing.T) {
	r, err := shipment.Pack(t.Context(), agent.Workspaces{}, workspaceAgent(t), remoteWorktree, remoteBin)
	if err != nil {
		t.Fatal(err)
	}
	seen := readTarMembers(t, r)
	assertNoUnsafeMembers(t, seen)
	raw, ok := seen[backendfixture.WorkspaceFile]
	if !ok {
		t.Fatalf("the tar is missing %s (has %v)", backendfixture.WorkspaceFile, slices.Sorted(maps.Keys(seen)))
	}
	var document backendfixture.Workspace
	if err := json.Unmarshal([]byte(raw), &document); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(document.Persona, remoteWorktree) {
		t.Fatalf("the persona keeps the token: %q", document.Persona)
	}
	if len(document.Hooks) != 1 || document.Hooks[0].Command[0] != remoteBin {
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

func TestPackKeepsTheServerEnvironmentOffTheLocalDisk(t *testing.T) {
	scratch := t.TempDir()
	t.Setenv("TMPDIR", scratch)
	const secret = "env-secret-value-7Hq2Lm"
	assigned := workspaceAgent(t, agent.MCPServer{Name: "docs", Command: "docs-bin", Env: map[string]string{"TOKEN": secret}})
	r, err := shipment.Pack(t.Context(), agent.Workspaces{}, assigned, "/srv/work/proj", remoteBin)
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
