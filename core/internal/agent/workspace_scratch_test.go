package agent

import (
	"context"
	"io/fs"
	"os"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/backendfixture"
)

type scratchProbe struct {
	perm *fs.FileMode
}

func (p scratchProbe) PrepareWorkspace(_ context.Context, workspace contracts.Workspace) error {
	info, err := os.Stat(workspace.Dir)
	if err != nil {
		return err
	}
	*p.perm = info.Mode().Perm()
	panic("scratch probe")
}

func leftoverScratch(t *testing.T, tmp string) []fs.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestWorkspaceScratchIsPrivateAndGoneWhenThePreparerPanics(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	var perm fs.FileMode
	const kind = "scratchprobe"
	contracts.Default.Register(contracts.Plugin{
		Manifest:    contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Declaration: &contracts.BackendDeclaration{Workspace: scratchProbe{perm: &perm}},
	})
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the probe did not panic")
			}
		}()
		files, err := prepareWorkspace(t.Context(), kind, workspaceInput{worktree: t.TempDir()})
		t.Fatalf("the probe returned %v, %v instead of panicking", files, err)
	}()
	if perm != 0o700 {
		t.Fatalf("the scratch directory is %o, want 0700: it holds the servers' environment values", perm)
	}
	if left := leftoverScratch(t, tmp); len(left) != 0 {
		t.Fatalf("the scratch directory survived a panic: %v", left)
	}
}

func TestWorkspaceScratchIsGoneWhenThePreparerFails(t *testing.T) {
	ensureFixtureDeclared()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	_, err := prepareWorkspace(t.Context(), backendfixture.Kind, workspaceInput{worktree: t.TempDir(), persona: backendfixture.FailPersona})
	if err == nil {
		t.Fatal("prepareWorkspace accepted a workspace the fixture refuses")
	}
	if left := leftoverScratch(t, tmp); len(left) != 0 {
		t.Fatalf("the scratch directory survived a refusal: %v", left)
	}
}
