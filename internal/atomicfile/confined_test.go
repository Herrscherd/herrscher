package atomicfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestWriteInStaysInsideItsRoot(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	if err := WriteIn(root, "state.json", []byte("new\n"), 0o640); err != nil {
		t.Fatalf("WriteIn: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil || string(raw) != "new\n" {
		t.Fatalf("content = %q, %v; want new", raw, err)
	}
	info, err := os.Stat(filepath.Join(dir, "state.json"))
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, %v; want 0640", info.Mode().Perm(), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v, %v; want only state.json", entries, err)
	}
}

func TestWriteInReplacesALinkWithoutWritingThroughIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on windows")
	}
	dir, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, "target")
	if err := os.Symlink(target, filepath.Join(dir, "state.json")); err != nil {
		t.Fatal(err)
	}
	root := openTestRoot(t, dir)
	if err := WriteIn(root, "state.json", []byte("new\n"), 0o600); err != nil {
		t.Fatalf("WriteIn over a link: %v", err)
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Fatalf("the link target outside the root was written: %v", statErr)
	}
	info, err := os.Lstat(filepath.Join(dir, "state.json"))
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("state.json = %v, %v; want a regular file replacing the link", info, err)
	}
}

func TestWriteStreamWritesWhatTheStreamYields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	body := strings.Repeat("{\"line\":1}\n", 1<<14)
	if err := WriteStream(path, strings.NewReader(body), 0o600); err != nil {
		t.Fatalf("WriteStream: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != body {
		t.Fatalf("streamed %d bytes, read back %d, %v", len(body), len(raw), err)
	}
}

func TestWriteStreamOfAnEmptyStreamReplacesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(path, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteStream(path, strings.NewReader(""), 0o600); err != nil {
		t.Fatalf("WriteStream: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) != 0 {
		t.Fatalf("content = %q, %v; want empty", raw, err)
	}
}

func openTestRoot(t *testing.T, dir string) *os.Root {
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

func TestWriteInNestedNameStagesBesideItsTarget(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	if err := os.Mkdir(filepath.Join(dir, "versions"), 0o700); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "versions", ".SKILL.md.4242520")
	if err := os.WriteFile(stale, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := WriteIn(root, "versions/SKILL.md", []byte("new\n"), 0o600); err != nil {
		t.Fatalf("WriteIn nested: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "versions", "SKILL.md"))
	if err != nil || string(raw) != "new\n" {
		t.Fatalf("content = %q, %v; want new", raw, err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "versions"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v, %v; want only SKILL.md", entries, err)
	}
}
