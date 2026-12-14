package agent

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestWorkspaceScratchIsPrivateAndGoneWhenThePreparerPanics(t *testing.T) {
	worktree := t.TempDir()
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
		files, err := prepareWorkspace(t.Context(), kind, workspaceInput{worktree: worktree})
		t.Fatalf("the probe returned %v, %v instead of panicking", files, err)
	}()
	if perm != 0o700 {
		t.Fatalf("the scratch directory is %o, want 0700: it holds the servers' environment values", perm)
	}
	if left := leftoverScratch(t, filepath.Join(worktree, scratchDir)); len(left) != 0 {
		t.Fatalf("the scratch directory survived a panic: %v", left)
	}
}

func TestWorkspaceScratchIsGoneWhenThePreparerFails(t *testing.T) {
	ensureFixtureDeclared()
	worktree := t.TempDir()
	_, err := prepareWorkspace(t.Context(), backendfixture.Kind, workspaceInput{worktree: worktree, persona: backendfixture.FailPersona})
	if err == nil {
		t.Fatal("prepareWorkspace accepted a workspace the fixture refuses")
	}
	if left := leftoverScratch(t, filepath.Join(worktree, scratchDir)); len(left) != 0 {
		t.Fatalf("the scratch directory survived a refusal: %v", left)
	}
}

func TestWorkspaceScratchSweepsTheLeftoverOfAnEarlierPreparer(t *testing.T) {
	worktree := t.TempDir()
	tmp := filepath.Join(worktree, scratchDir)
	abandoned := filepath.Join(tmp, workspaceScratchPrefix+"abandoned")
	live := filepath.Join(tmp, workspaceScratchPrefix+"live")
	for _, dir := range []string{abandoned, live} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(abandoned, old, old); err != nil {
		t.Fatal(err)
	}

	scratch, err := prepareScratch(worktree)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { removeScratch(scratch) })
	if _, err := os.Stat(abandoned); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the abandoned preparer directory survived the next preparation: %v", err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("a recent preparer directory was swept: %v", err)
	}
}
