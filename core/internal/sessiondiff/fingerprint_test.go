package sessiondiff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffKeepsFingerprintOnlyForStableRegularFiles(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), strings.Repeat("changed\n", 200))
	writeFile(t, filepath.Join(dir, "big.txt"), strings.Repeat("x", 4096))
	writeFile(t, filepath.Join(dir, "small.txt"), "hello\n")
	if err := os.Symlink("small.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	limits := Limits{FilePatchBytes: 1024, TotalPatchBytes: defaultTotalPatchBytes, MaxFiles: defaultMaxFiles}

	changes, err := Diff(t.Context(), dir, "", limits)
	if err != nil {
		t.Fatalf("Diff refused a worktree holding non-hashable entries: %v", err)
	}
	cases := []struct {
		name string
		path string
		want string
	}{
		{name: "truncated tracked file", path: "a.txt", want: ""},
		{name: "truncated untracked file", path: "big.txt", want: ""},
		{name: "symbolic link", path: "link.txt", want: ""},
		{name: "stable regular file", path: "small.txt", want: strings.TrimSpace(runGit(t, dir, "hash-object", "small.txt"))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileNamed(t, changes, tc.path).Fingerprint; got != tc.want {
				t.Fatalf("fingerprint of %s = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestDiffLeavesDeletedFileWithoutFingerprint(t *testing.T) {
	dir := newRepo(t)
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := fileNamed(t, changes, "a.txt").Fingerprint; got != "" {
		t.Fatalf("deleted file fingerprint = %q", got)
	}
}

func TestHashFilesReturnsNoFingerprintForEntriesThatAreNotRegularFiles(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "sub", "inner.txt"), "inner\n")
	writeFile(t, filepath.Join(dir, "plain.txt"), "plain\n")
	if err := os.Symlink("plain.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "huge.bin"), "")
	if err := os.Truncate(filepath.Join(dir, "huge.bin"), maxFingerprintBytes+1); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		file   File
		wantOK bool
	}{
		{name: "gitlink checkout is a directory", file: File{Path: "sub", Status: StatusModified}},
		{name: "vanished entry", file: File{Path: "gone.txt", Status: StatusModified}},
		{name: "deleted entry", file: File{Path: "a.txt", Status: StatusDeleted}},
		{name: "symbolic link", file: File{Path: "link.txt", Status: StatusAdded}},
		{name: "beyond the size cap", file: File{Path: "huge.bin", Status: StatusAdded}},
		{name: "regular file", file: File{Path: "plain.txt", Status: StatusAdded}, wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hashes, err := hashFiles(t.Context(), dir, []File{tc.file})
			if err != nil {
				t.Fatalf("hashFiles failed on %s: %v", tc.name, err)
			}
			if tc.wantOK != (hashes[0] != "") {
				t.Fatalf("hash of %s = %q, want present=%v", tc.name, hashes[0], tc.wantOK)
			}
		})
	}
}
