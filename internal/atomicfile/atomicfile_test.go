package atomicfile

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWriteReplacesContentAndGivesPerm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := Write(path, []byte("new\n"), 0o640); err != nil {
		t.Fatalf("Write: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "new\n" {
		t.Fatalf("content = %q, %v; want new", raw, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v; want 0640", info.Mode().Perm())
	}
}

func TestWriteRenameFailureLeavesNoStagedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("block the target with a directory: %v", err)
	}
	err := Write(path, []byte("new\n"), 0o600)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("Write onto a directory error = %v; want an error naming %q", err, path)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "state" {
		t.Fatalf("entries = %v, %v; want only the blocking directory", entries, err)
	}
}

func TestSweepRemovesStaleStagingFilesOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	stale := filepath.Join(dir, ".state.json.4242517")
	kept := []string{"state.json", "state.json.bak", ".state.json.keep", ".state.json.tmp", ".state.jsonx.42", "other.json.1"}
	for _, name := range append([]string{filepath.Base(stale)}, kept...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := sweepFile(path); err != nil {
		t.Fatalf("sweepFile: %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale staging file survived the sweep: %v", err)
	}
	for _, name := range kept {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("sweepFile removed %s, which is not a stale staging file of state.json: %v", name, err)
		}
	}
}

func TestSweepKeepsAFreshStagingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	live := filepath.Join(dir, ".state.json.4242518")
	if err := os.WriteFile(live, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sweepFile(path); err != nil {
		t.Fatalf("sweepFile: %v", err)
	}
	if _, err := os.Stat(live); err != nil {
		t.Fatalf("sweepFile removed a staging file that a live writer may hold: %v", err)
	}
}

func TestSweepReportsARemovalFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root, where directory modes do not block removal")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	stale := filepath.Join(dir, ".state.json.4242519")
	if err := os.WriteFile(stale, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	if err := sweepFile(path); err == nil {
		t.Fatal("sweepFile of a stale file in a read-only directory returned no error")
	}
}

func TestSweepOfAMissingDirectoryIsNotAnError(t *testing.T) {
	if err := sweepFile(filepath.Join(t.TempDir(), "absent", "state.json")); err != nil {
		t.Fatalf("sweepFile of a missing directory: %v", err)
	}
}

func TestConcurrentWritersOfOneFileDoNotClash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	var wg sync.WaitGroup
	errs := make(chan error, 8*20)
	for writer := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				errs <- Write(path, []byte(fmt.Sprintf("writer %d\n", writer)), 0o600)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent write failed: %v", err)
		}
	}
}

func TestConcurrentSweepNeverFailsAWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	var wg sync.WaitGroup
	errs := make(chan error, 8*20)
	for writer := range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 20 {
				errs <- Write(path, []byte(fmt.Sprintf("writer %d\n", writer)), 0o600)
			}
		}()
		go func() {
			defer wg.Done()
			for range 20 {
				if err := sweepFile(path); err != nil {
					t.Errorf("sweepFile: %v", err)
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("write failed under a concurrent sweep: %v", err)
		}
	}
}

func TestSweepDirRemovesOnlyStaleStagingFilesOfTheSuffix(t *testing.T) {
	dir := t.TempDir()
	stale := []string{".ghost.jsonl.4242520"}
	aged := []string{".other.4242521", ".ghost.other.4242524", "ghost.jsonl"}
	kept := []string{".ghost.jsonl.keep", ".ghost.jsonl.4242522", ".jsonl.4242523"}
	for _, name := range slices.Concat(stale, aged, kept) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	for _, name := range slices.Concat(stale, aged) {
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := sweepDir(dir, ".jsonl"); err != nil {
		t.Fatalf("sweepDir: %v", err)
	}
	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("sweepDir left the stale staging file %s: %v", name, err)
		}
	}
	for _, name := range slices.Concat(aged, kept) {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("sweepDir removed %s, which is not a stale staging file of a .jsonl target: %v", name, err)
		}
	}
}

func TestSweepDirOfAMissingDirectoryIsNotAnError(t *testing.T) {
	if err := sweepDir(filepath.Join(t.TempDir(), "absent"), ".jsonl"); err != nil {
		t.Fatalf("sweepDir of a missing directory: %v", err)
	}
}

func TestReadersNeverSeeAPartialReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	first := bytes.Repeat([]byte("a"), 1<<16)
	second := bytes.Repeat([]byte("b"), 1<<16)
	if err := Write(path, first, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	stop := make(chan struct{})
	var readers sync.WaitGroup
	readers.Add(1)
	go readUntilStopped(t, path, first, second, stop, &readers)
	replaceAlternately(t, path, first, second)
	close(stop)
	readers.Wait()
}

func readUntilStopped(t *testing.T, path string, first, second []byte, stop <-chan struct{}, done *sync.WaitGroup) {
	t.Helper()
	defer done.Done()
	for {
		select {
		case <-stop:
			return
		default:
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read during replacement: %v", err)
			return
		}
		if !bytes.Equal(raw, first) && !bytes.Equal(raw, second) {
			t.Errorf("reader saw %d bytes that are neither the old nor the new file", len(raw))
			return
		}
	}
}

func replaceAlternately(t *testing.T, path string, first, second []byte) {
	t.Helper()
	for round := range 200 {
		content := first
		if round%2 == 0 {
			content = second
		}
		if err := Write(path, content, 0o600); err != nil {
			t.Fatalf("Write round %d: %v", round, err)
		}
	}
}

func TestCommitStagesAgainWhenItsStagingFileWasSwept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	staged, err := Stage(path, []byte("new\n"), 0o600)
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	dir := filepath.Dir(path)
	swept := false
	staged.rename = func(from, to string) error {
		if !swept {
			swept = true
			if removeErr := os.Remove(filepath.Join(dir, from)); removeErr != nil {
				t.Fatalf("simulate a sweep: %v", removeErr)
			}
		}
		return os.Rename(filepath.Join(dir, from), filepath.Join(dir, to))
	}
	if err = staged.Commit(); err != nil {
		t.Fatalf("Commit after its staging file was swept: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "new\n" {
		t.Fatalf("content = %q, %v; want new", raw, err)
	}
}

func TestUpdateKeepsEveryConcurrentChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "defaults.json")
	const writers, rounds = 8, 25
	var wg sync.WaitGroup
	errs := make(chan error, writers*rounds)
	for writer := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := range rounds {
				entry := fmt.Sprintf("writer %d round %d\n", writer, round)
				errs <- Update(context.Background(), path, 0o600, func(current []byte) ([]byte, error) {
					return append(bytes.Clone(current), entry...), nil
				})
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Update: %v", err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != writers*rounds {
		t.Fatalf("file holds %d changes, want %d: a concurrent update was lost", lines, writers*rounds)
	}
}

func sweepFile(path string) error {
	return WithRoot(filepath.Dir(path), func(root *os.Root) error {
		return SweepIn(root, filepath.Base(path))
	})
}

func sweepDir(dir, suffix string) error {
	return WithRoot(dir, func(root *os.Root) error {
		return SweepDirIn(root, suffix)
	})
}
