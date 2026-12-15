package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestMakeScratchIsPrivateAndRemovedByCleanup(t *testing.T) {
	scratch, cleanup, err := MakeScratch(t.TempDir(), "tmp", "job-")
	if err != nil {
		t.Fatalf("MakeScratch: %v", err)
	}
	info, err := os.Stat(scratch)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Fatalf("the scratch directory is %o, want 0700", perm)
	}
	cleanup()
	if _, err := os.Stat(scratch); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the scratch directory survived its cleanup: %v", err)
	}
}

func TestCleanupRemovesTheParentsItCreatedButNotUsedOnes(t *testing.T) {
	base := t.TempDir()
	first, cleanupFirst, err := MakeScratch(base, filepath.Join("herrscher", "tmp"), "job-")
	if err != nil {
		t.Fatal(err)
	}
	second, cleanupSecond, err := MakeScratch(base, filepath.Join("herrscher", "tmp"), "job-")
	if err != nil {
		t.Fatal(err)
	}
	cleanupSecond()
	if _, err := os.Stat(second); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the second scratch directory survived its cleanup: %v", err)
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("the first scratch directory was removed with the second: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "herrscher")); err != nil {
		t.Fatalf("the parents still in use were removed: %v", err)
	}
	cleanupFirst()
	if _, err := os.Stat(filepath.Join(base, "herrscher")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the parents created for the scratch directories survived: %v", err)
	}
}

func TestMakeScratchRetriesWhenAnotherPreparerPrunesTheParentItCreated(t *testing.T) {
	base := t.TempDir()
	rel := filepath.Join("herrscher", "tmp")
	dir := filepath.Join(base, rel)
	pruned := false
	scratch, cleanup, err := makeScratch(base, rel, "job-", func() {
		if pruned {
			return
		}
		pruned = true
		if err := os.Remove(dir); err != nil {
			t.Fatalf("prune the parent between its creation and its use: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("MakeScratch after its parent was pruned: %v", err)
	}
	defer cleanup()
	if !pruned {
		t.Fatal("the parent was never pruned: the race did not happen")
	}
	if _, err := os.Stat(scratch); err != nil {
		t.Fatalf("the scratch directory is missing: %v", err)
	}
}

func TestSweepLocksThroughTheRootNotThePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory swapped for a symbolic link is not portable to windows")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "scratch-root")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	live, cleanup, err := MakeScratch(dir, "", "job-")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	name := filepath.Base(live)
	makeOld(t, live)

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	moved := filepath.Join(base, "moved")
	elsewhere := filepath.Join(base, "elsewhere")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, dir); err != nil {
		t.Fatal(err)
	}
	impostor := filepath.Join(elsewhere, name)
	if err := os.MkdirAll(impostor, 0o700); err != nil {
		t.Fatal(err)
	}
	makeOld(t, impostor)

	if err := removeAbandonedScratch(root, name); err != nil {
		t.Fatalf("removeAbandonedScratch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved, name)); err != nil {
		t.Fatalf("the scratch held by a live preparer was swept through the path: %v", err)
	}
	if _, err := os.Stat(impostor); err != nil {
		t.Fatalf("the sweep locked a directory outside the root: %v", err)
	}
}

func TestSweepKeepsAScratchHeldByALivePreparer(t *testing.T) {
	dir := t.TempDir()
	live, cleanup, err := MakeScratch(dir, "", "job-")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	makeOld(t, live)

	other, otherCleanup, err := MakeScratch(dir, "", "job-")
	if err != nil {
		t.Fatal(err)
	}
	defer otherCleanup()
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("a scratch held by a live preparer was swept: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("the new scratch directory is missing: %v", err)
	}
}

func TestSweepRemovesAnAbandonedScratchOfItsPrefixOnly(t *testing.T) {
	dir := t.TempDir()
	abandoned := filepath.Join(dir, "job-abandoned")
	unrelated := filepath.Join(dir, "other-abandoned")
	for _, path := range []string{abandoned, unrelated} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		makeOld(t, path)
	}

	_, cleanup, err := MakeScratch(dir, "", "job-")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if _, err := os.Stat(abandoned); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the abandoned scratch directory survived the next MakeScratch: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("MakeScratch swept a directory without its prefix: %v", err)
	}
}

func TestWriteSweepsTheStaleStagingFilesOfItsTarget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	stale := filepath.Join(dir, ".state.json.4242520")
	fresh := filepath.Join(dir, ".state.json.4242521")
	for _, name := range []string{stale, fresh} {
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}

	if err := Write(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if _, err := os.Stat(stale); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Write left the stale staging file of its target: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("Write removed a staging file a live writer may hold: %v", err)
	}
}

func makeOld(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}
