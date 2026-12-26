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

func TestReadUncommittedCountsARenameOnceWhateverItsColumn(t *testing.T) {
	tests := []struct {
		name   string
		rename func(t *testing.T, dir string)
	}{
		{name: "staged in the index column", rename: func(t *testing.T, dir string) {
			t.Helper()
			git(t, dir, "mv", "old.txt", "new.txt")
		}},
		{name: "in the worktree column after intent to add", rename: func(t *testing.T, dir string) {
			t.Helper()
			if err := os.Rename(filepath.Join(dir, "old.txt"), filepath.Join(dir, "new.txt")); err != nil {
				t.Fatal(err)
			}
			git(t, dir, "add", "-N", "new.txt")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := emptyTarget(t)
			write(t, filepath.Join(dir, "old.txt"), "kept\n")
			git(t, dir, "add", "old.txt")
			git(t, dir, "commit", "-q", "-m", "old")
			test.rename(t, dir)
			got, err := ReadUncommitted(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			if got.Files != 1 || got.Bytes != int64(len("kept\n")) {
				t.Fatalf("got %+v, want the renamed file counted once", got)
			}
		})
	}
}
