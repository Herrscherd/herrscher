package sessionmove

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadUncommittedCountsTheFilesAndTheirBytesWithoutWriting(t *testing.T) {
	dir := emptyTarget(t)
	write(t, filepath.Join(dir, "staged.txt"), "staged\n")
	git(t, dir, "add", "staged.txt")
	write(t, filepath.Join(dir, "fresh.txt"), "new\n")
	before := headOrNone(t, dir)
	got, err := ReadUncommitted(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Files != 2 {
		t.Fatalf("files = %d, want the staged and the untracked file", got.Files)
	}
	if want := int64(len("staged\n") + len("new\n")); got.Bytes != want {
		t.Fatalf("bytes = %d, want %d", got.Bytes, want)
	}
	if after := headOrNone(t, dir); after != before {
		t.Fatalf("reading the state moved HEAD from %s to %s", before, after)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "index.lock")); err == nil {
		t.Fatal("reading the state left an index lock")
	}
}
