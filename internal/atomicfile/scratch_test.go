package atomicfile

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
	"github.com/Herrscherd/herrscher/internal/localname"
)

func openRootAt(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return root
}

func makeScratchAt(t *testing.T, dir, rel string) (string, func()) {
	t.Helper()
	scratch, cleanup, err := MakeScratchIn(openRootAt(t, dir), rel, "job-")
	if err != nil {
		t.Fatalf("MakeScratchIn: %v", err)
	}
	return scratch, cleanup
}

func TestMakeScratchIsPrivateAndRemovedByCleanup(t *testing.T) {
	scratch, cleanup := makeScratchAt(t, t.TempDir(), "tmp")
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
	root := openRootAt(t, base)
	rel := filepath.Join("herrscher", "tmp")
	first, cleanupFirst, err := MakeScratchIn(root, rel, "job-")
	if err != nil {
		t.Fatal(err)
	}
	second, cleanupSecond, err := MakeScratchIn(root, rel, "job-")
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
	root := openRootAt(t, base)
	pruned := false
	scratch, cleanup, err := makeScratch(context.Background(), root, rel, "job-", scratchSeams{
		afterMkdir: func() {
			if pruned {
				return
			}
			pruned = true
			if err := root.Remove(rel); err != nil {
				t.Fatalf("prune the parent between its creation and its use: %v", err)
			}
		},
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

func TestMakeScratchStopsWaitingForItsLockWhenTheContextEnds(t *testing.T) {
	root := openRootAt(t, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, _, err := makeScratch(ctx, root, "state", "job-", scratchSeams{
		beforeLock: func(name string) {
			release, lockErr := filelock.AcquireIn(context.Background(), root, filepath.Join("state", name, scratchLock))
			if lockErr != nil {
				t.Fatal(lockErr)
			}
			t.Cleanup(release)
			cancel()
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("makeScratch = %v, want it to stop with the context", err)
	}
}

func TestMakeScratchLocksThroughTheRootNotThePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory swapped for a symbolic link is not portable to windows")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "state")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	moved := filepath.Join(base, "moved")
	swapped := false
	scratch, cleanup, err := makeScratch(context.Background(), openRootAt(t, base), "state", "job-", scratchSeams{
		beforeLock: func(name string) {
			swapped = true
			swapForLink(t, dir, moved, elsewhere, name)
		},
	})
	if err != nil {
		t.Fatalf("MakeScratch after its directory was swapped for a symbolic link: %v", err)
	}
	if !swapped {
		t.Fatal("the directory was never swapped: the race did not happen")
	}
	assertLockStayedInRoot(t, elsewhere, moved, filepath.Base(scratch))
	cleanup()
	remaining, err := os.ReadDir(moved)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("cleanup left %d entries in the directory the root holds", len(remaining))
	}
}

func swapForLink(t *testing.T, dir, moved, target, name string) {
	t.Helper()
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(target, name), 0o700); err != nil {
		t.Fatal(err)
	}
}

func assertLockStayedInRoot(t *testing.T, elsewhere, moved, scratchName string) {
	t.Helper()
	linked, err := os.ReadDir(filepath.Join(elsewhere, scratchName))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range linked {
		if entry.Name() == scratchLock {
			t.Fatal("the lock of the scratch directory was taken through the path the link names")
		}
	}
	if _, err = os.Stat(filepath.Join(moved, scratchName, scratchLock)); err != nil {
		t.Fatalf("the lock of the scratch directory is not in the directory the root holds: %v", err)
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
	live, cleanup := makeScratchAt(t, dir, "")
	defer cleanup()
	name := filepath.Base(live)
	makeOld(t, live)

	root := openRootAt(t, dir)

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
	live, cleanup := makeScratchAt(t, dir, "")
	defer cleanup()
	makeOld(t, live)

	other, otherCleanup := makeScratchAt(t, dir, "")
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

	_, cleanup := makeScratchAt(t, dir, "")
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

func TestNamesOutsideTheRootAreRefusedWithoutLooping(t *testing.T) {
	root := openRootAt(t, t.TempDir())
	names := []string{string(filepath.Separator) + "outside", "..", filepath.Join("..", "outside")}
	unchanged := func(current []byte) ([]byte, error) { return current, nil }
	operations := map[string]func(name string) error{
		"MakeScratchIn": func(name string) error {
			_, cleanup, err := MakeScratchIn(root, name, "job-")
			if err == nil {
				cleanup()
			}
			return err
		},
		"StageIn": func(name string) error {
			staged, err := StageIn(root, name, []byte("x"), 0o600)
			if err == nil {
				err = staged.Abort()
			}
			return err
		},
		"WriteIn": func(name string) error {
			return WriteIn(root, name, []byte("x"), 0o600)
		},
		"UpdateIn": func(name string) error {
			return UpdateIn(t.Context(), root, name, 0o600, unchanged)
		},
		"SweepIn": func(name string) error {
			return SweepIn(root, name)
		},
	}
	for operation, run := range operations {
		for _, name := range names {
			if err := returnWithin(t, func() error { return run(name) }); !errors.Is(err, localname.ErrNotLocal) {
				t.Errorf("%s(%q) = %v, want localname.ErrNotLocal", operation, name, err)
			}
		}
	}
}

func returnWithin(t *testing.T, run func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- run() }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the call did not return: it loops on a name outside its root")
	}
	return nil
}

func makeOld(t *testing.T, path string) {
	t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}
