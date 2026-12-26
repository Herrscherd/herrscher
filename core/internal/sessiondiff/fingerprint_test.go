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

func TestUntrackedFingerprintSkipsEntriesThatAreNotRegularFiles(t *testing.T) {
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
	shown := plainObjectPatch(t, dir)
	cases := []struct {
		name string
		file File
		want string
	}{
		{name: "gitlink checkout is a directory", file: File{Path: "sub", Status: StatusModified, Patch: shown}},
		{name: "vanished entry", file: File{Path: "gone.txt", Status: StatusModified, Patch: shown}},
		{name: "deleted entry", file: File{Path: "a.txt", Status: StatusDeleted, Patch: shown}},
		{name: "symbolic link to a readable file", file: File{Path: "link.txt", Status: StatusAdded, Patch: shown}},
		{name: "beyond the size cap", file: File{Path: "huge.bin", Status: StatusAdded, Patch: shown}},
		{name: "regular file", file: File{Path: "plain.txt", Status: StatusAdded, Patch: shown}, want: plainObjectID(t, dir)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := []File{tc.file}
			if err := assignUntrackedFingerprints(t.Context(), dir, files); err != nil {
				t.Fatalf("assignUntrackedFingerprints failed on %s: %v", tc.name, err)
			}
			if files[0].Fingerprint != tc.want {
				t.Fatalf("fingerprint of %s = %q, want %q", tc.name, files[0].Fingerprint, tc.want)
			}
		})
	}
}

func plainObjectID(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(runGit(t, dir, "hash-object", "plain.txt"))
}

func plainObjectPatch(t *testing.T, dir string) string {
	t.Helper()
	return "diff --git a/plain.txt b/plain.txt\nnew file mode 100644\nindex 0000000000000000000000000000000000000000.." + plainObjectID(t, dir) + "\n"
}

func TestDiffFingerprintsTrackedFileWithTheObjectOfThePatch(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	file := fileNamed(t, changes, "a.txt")
	if want := strings.TrimSpace(runGit(t, dir, "hash-object", "a.txt")); file.Fingerprint != want {
		t.Fatalf("fingerprint = %q, want the object shown in the patch %q", file.Fingerprint, want)
	}
}

func TestDiffFingerprintsUntrackedFileWithItsCleanedObject(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.txt text eol=lf\n")
	writeFile(t, filepath.Join(dir, "crlf.txt"), "one\r\ntwo\r\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(runGit(t, dir, "hash-object", "crlf.txt"))
	if got := fileNamed(t, changes, "crlf.txt").Fingerprint; got != want {
		t.Fatalf("fingerprint = %q, want the cleaned object %q", got, want)
	}
}

func TestUntrackedFingerprintRefusesFileChangedAfterItsPatch(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "new.txt"), "one\n")
	patch, err := untrackedPatch(t.Context(), dir, "new.txt")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "new.txt"), "two\n")

	files := []File{{Path: "new.txt", Status: StatusAdded, Patch: patch}}
	if err := assignUntrackedFingerprints(t.Context(), dir, files); err != nil {
		t.Fatal(err)
	}
	if got := files[0].Fingerprint; got != "" {
		t.Fatalf("fingerprint = %q, want none: the object shown is not the object on disk", got)
	}
}

func TestDiffRefusesUnreadableTrackedFileInsteadOfFingerprintingIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	dir := newRepo(t)
	path := filepath.Join(dir, "a.txt")
	writeFile(t, path, "changed\n")
	if err := os.Chmod(path, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Error(err)
		}
	})

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err == nil {
		t.Fatalf("Diff returned %+v for an unreadable tracked file, want an error", changes.Files)
	}
}

func TestDiffShowsRawContentWhenATextconvDriverIsConfigured(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "config", "diff.rot.textconv", "sed s/^/TXT:/")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "*.txt diff=rot\n")
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(dir, "fresh.txt"), "fresh\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path string
		want string
	}{
		{path: "a.txt", want: "+changed"},
		{path: "fresh.txt", want: "+fresh"},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			file := fileNamed(t, changes, tc.path)
			if strings.Contains(file.Patch, "TXT:") || !strings.Contains(file.Patch, tc.want) {
				t.Fatalf("patch of %s is not the raw content:\n%s", tc.path, file.Patch)
			}
			want := strings.TrimSpace(runGit(t, dir, "hash-object", tc.path))
			if file.Fingerprint != want {
				t.Fatalf("fingerprint of %s = %q, want the object of the file %q", tc.path, file.Fingerprint, want)
			}
		})
	}
}

func TestCommitFingerprintKeepsOnlyStableRegularFilesOnACleanWorktree(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "small.txt"), "hello\n")
	writeFile(t, filepath.Join(dir, ":magic.txt"), "magic\n")
	writeFile(t, filepath.Join(dir, "big.bin"), string(make([]byte, maxFingerprintBytes+1)))
	if err := os.Symlink("small.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "files")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if changes.HeadSHA == "" {
		t.Fatal("a clean worktree gave no headSha")
	}
	cases := []struct {
		path string
		want string
	}{
		{path: "small.txt", want: strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD:small.txt"))},
		{path: ":magic.txt", want: strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD::magic.txt"))},
		{path: "link.txt", want: ""},
		{path: "big.bin", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if got := fileNamed(t, changes, tc.path).Fingerprint; got != tc.want {
				t.Fatalf("fingerprint of %s on a clean worktree = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}
