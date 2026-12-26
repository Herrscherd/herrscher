package sessiondiff

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const testFileLimit = 100

func listFiles(t *testing.T, dir, query string, limit int) FileList {
	t.Helper()
	list, err := ListFiles(t.Context(), dir, query, limit)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestListFilesKeepsTrackedAndUntrackedButNotIgnored(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, ".gitignore"), "secret.env\n")
	writeFile(t, filepath.Join(dir, "secret.env"), "x\n")
	writeFile(t, filepath.Join(dir, "new", "file.go"), "package new\n")

	got := listFiles(t, dir, "", testFileLimit).Files
	want := []string{".gitignore", "a.txt", "new/file.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestListFilesLeavesOutATrackedFileDeletedFromDisk(t *testing.T) {
	dir := newRepo(t)
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}

	if got := listFiles(t, dir, "", testFileLimit).Files; len(got) != 0 {
		t.Fatalf("files = %q, want none", got)
	}
}

func TestListFilesLeavesOutATrackedFileWhoseFolderBecameAFile(t *testing.T) {
	dir := newRepo(t)
	folder := filepath.Join(dir, "pkg")
	writeFile(t, filepath.Join(folder, "x.go"), "package pkg\n")
	runGit(t, dir, "add", "-A")
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	writeFile(t, folder, "plain\n")

	got := listFiles(t, dir, "", testFileLimit).Files
	if want := []string{"a.txt", "pkg"}; !slices.Equal(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestListFilesEmptyListIsNotNull(t *testing.T) {
	dir := newRepo(t)
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}

	if got := listFiles(t, dir, "", testFileLimit).Files; got == nil {
		t.Fatal("files is nil, want an empty list")
	}
}

func TestListFilesRanksNamePrefixThenNameThenPath(t *testing.T) {
	dir := newRepo(t)
	for _, name := range []string{"zz/tools.go", "zz/mytools.go", "ab/tools/x.go", "tools.go"} {
		writeFile(t, filepath.Join(dir, name), "x\n")
	}

	got := listFiles(t, dir, "tools", testFileLimit).Files
	want := []string{"tools.go", "zz/tools.go", "zz/mytools.go", "ab/tools/x.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestListFilesMatchesWithoutRegardToCase(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "Read.txt"), "x\n")
	writeFile(t, filepath.Join(dir, "ab", "other-read.txt"), "x\n")

	got := listFiles(t, dir, "READ", testFileLimit).Files
	if want := []string{"Read.txt", "ab/other-read.txt"}; !slices.Equal(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestListFilesWithoutQueryIsAlphabetical(t *testing.T) {
	dir := newRepo(t)
	for _, name := range []string{"c.txt", "b/z.txt", "b/a.txt", "0.txt"} {
		writeFile(t, filepath.Join(dir, name), "x\n")
	}

	got := listFiles(t, dir, "", testFileLimit).Files
	want := []string{"0.txt", "a.txt", "b/a.txt", "b/z.txt", "c.txt"}
	if !slices.Equal(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestListFilesCapsAndMarksTruncation(t *testing.T) {
	dir := newRepo(t)
	for _, name := range []string{"b.txt", "c.txt"} {
		writeFile(t, filepath.Join(dir, name), "x\n")
	}

	list := listFiles(t, dir, "", 2)
	if want := []string{"a.txt", "b.txt"}; !slices.Equal(list.Files, want) || !list.Truncated {
		t.Fatalf("list = %+v, want %q truncated", list, want)
	}
}

func TestListFilesCapAtExactCountIsNotTruncated(t *testing.T) {
	dir := newRepo(t)

	if list := listFiles(t, dir, "", 1); list.Truncated {
		t.Fatalf("truncated with exactly one file: %+v", list)
	}
}

func TestListFilesKeepsExactNamesWithNewlineSpaceAndAccents(t *testing.T) {
	dir := newRepo(t)
	name := "we ird\nnamé.txt"
	writeFile(t, filepath.Join(dir, name), "x\n")

	got := listFiles(t, dir, "", testFileLimit).Files
	if !slices.Contains(got, name) {
		t.Fatalf("files = %q, want %q exact", got, name)
	}
}

func TestListFilesRefusesDirectoryOutsideRepository(t *testing.T) {
	_, err := ListFiles(t.Context(), t.TempDir(), "", testFileLimit)
	if !errors.Is(err, ErrGit) {
		t.Fatalf("err = %v, want ErrGit", err)
	}
}
