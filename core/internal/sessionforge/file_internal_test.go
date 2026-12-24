package sessionforge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func openForLine(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { obs.LogCleanup(file.Close()) })
	return file
}

func TestLineExistsStopsWhenTheContextIsCancelled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lineExists(ctx, openForLine(t, path), 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("lineExists under a cancelled context = %v, want context.Canceled", err)
	}
}

func TestLineExistsReadsOnlyUpToTheLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long.txt")
	long := strings.Repeat("x", 3*64*1024)
	if err := os.WriteFile(path, []byte(long+"\nsecond\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := lineExists(context.Background(), openForLine(t, path), 2); err != nil || !ok {
		t.Fatalf("line 2 across a long line: exists = %v, err = %v", ok, err)
	}
	if ok, err := lineExists(context.Background(), openForLine(t, path), 4); err != nil || ok {
		t.Fatalf("line 4 past the end: exists = %v, err = %v", ok, err)
	}
}
