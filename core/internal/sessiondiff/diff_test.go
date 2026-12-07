package sessiondiff

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\ntwo\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	runGit(t, dir, "checkout", "-q", "-b", "session/x")
	return dir
}

func fileNamed(t *testing.T, changes Changes, path string) File {
	t.Helper()
	for _, file := range changes.Files {
		if file.Path == path {
			return file
		}
	}
	t.Fatalf("no file %q in %+v", path, changes.Files)
	return File{}
}

func TestDiffCountsCommittedAndUncommittedChanges(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nthree\n")
	writeFile(t, filepath.Join(dir, "b.txt"), "fresh\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "work")
	writeFile(t, filepath.Join(dir, "b.txt"), "fresh\nmore\n")
	writeFile(t, filepath.Join(dir, "c.txt"), "untracked\n")

	changes, err := Diff(t.Context(), dir, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if changes.Base != "main" {
		t.Fatalf("base = %q, want main", changes.Base)
	}
	if strings.TrimSpace(runGit(t, dir, "rev-parse", "main")) != changes.MergeBase {
		t.Fatalf("merge base = %q", changes.MergeBase)
	}
	a := fileNamed(t, changes, "a.txt")
	if a.Status != StatusModified || a.Added != 1 || a.Removed != 1 {
		t.Fatalf("a.txt = %+v", a)
	}
	b := fileNamed(t, changes, "b.txt")
	if b.Status != StatusAdded || b.Added != 2 || b.Removed != 0 {
		t.Fatalf("b.txt = %+v", b)
	}
	c := fileNamed(t, changes, "c.txt")
	if c.Status != StatusAdded || c.Added != 1 {
		t.Fatalf("c.txt = %+v", c)
	}
	if changes.Totals != (Totals{Files: 3, Added: 4, Removed: 1}) {
		t.Fatalf("totals = %+v", changes.Totals)
	}
	if !strings.Contains(c.Patch, "+untracked") {
		t.Fatalf("untracked patch missing content: %q", c.Patch)
	}
}

func TestDiffReportsRenameAndDeletion(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "gone.txt"), "bye\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "add gone")
	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, filepath.Join(dir, "gone.txt"), "bye\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "add gone on main")
	runGit(t, dir, "checkout", "-q", "-b", "session/y")
	runGit(t, dir, "mv", "a.txt", "renamed.txt")
	runGit(t, dir, "rm", "-q", "gone.txt")
	runGit(t, dir, "commit", "-q", "-m", "rename and delete")

	changes, err := Diff(t.Context(), dir, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	renamed := fileNamed(t, changes, "renamed.txt")
	if renamed.Status != StatusRenamed || renamed.OldPath != "a.txt" {
		t.Fatalf("renamed = %+v", renamed)
	}
	deleted := fileNamed(t, changes, "gone.txt")
	if deleted.Status != StatusDeleted || deleted.Removed != 1 {
		t.Fatalf("deleted = %+v", deleted)
	}
}

func TestDiffFlagsBinaryFilesWithoutLineCounts(t *testing.T) {
	dir := newRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "blob.bin"), []byte{0, 1, 2, 3, 0, 255}, 0o644); err != nil {
		t.Fatal(err)
	}

	changes, err := Diff(t.Context(), dir, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	blob := fileNamed(t, changes, "blob.bin")
	if !blob.Binary || blob.Added != 0 || blob.Removed != 0 || blob.Status != StatusAdded {
		t.Fatalf("blob = %+v", blob)
	}
	if blob.Truncated {
		t.Fatal("binary file marked truncated without content")
	}
}

func TestDiffTruncatesPerFileAndInTotal(t *testing.T) {
	dir := newRepo(t)
	long := strings.Repeat("line of text\n", 40)
	writeFile(t, filepath.Join(dir, "one.txt"), long)
	writeFile(t, filepath.Join(dir, "two.txt"), long)
	writeFile(t, filepath.Join(dir, "three.txt"), long)

	limits := Limits{FilePatchBytes: 100, TotalPatchBytes: 250}
	changes, err := Diff(t.Context(), dir, limits)
	if err != nil {
		t.Fatal(err)
	}
	if !changes.Truncated {
		t.Fatal("top level not truncated")
	}
	var used int
	for _, file := range changes.Files {
		if !file.Truncated {
			t.Fatalf("%s not truncated: %+v", file.Path, file)
		}
		if len(file.Patch) > limits.FilePatchBytes {
			t.Fatalf("%s patch %d bytes over per-file limit", file.Path, len(file.Patch))
		}
		used += len(file.Patch)
	}
	if used > limits.TotalPatchBytes {
		t.Fatalf("patches use %d bytes over total limit %d", used, limits.TotalPatchBytes)
	}
	if changes.Totals.Added != 120 {
		t.Fatalf("totals must count every line even when patches are cut, got %+v", changes.Totals)
	}
}

func TestDiffLeavesCompleteFilesUntruncated(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "small.txt"), "tiny\n")

	changes, err := Diff(t.Context(), dir, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if changes.Truncated || fileNamed(t, changes, "small.txt").Truncated {
		t.Fatalf("small change reported truncated: %+v", changes)
	}
}

func TestDiffIsReadOnlyForTheRealIndex(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	runGit(t, dir, "status", "--porcelain")
	indexPath := filepath.Join(dir, ".git", "index")
	before, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = Diff(t.Context(), dir, DefaultLimits()); err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("the real index changed")
	}
	if status := runGit(t, dir, "status", "--porcelain"); !strings.Contains(status, "?? new.txt") {
		t.Fatalf("untracked file no longer reported: %q", status)
	}
}

func TestDiffPrefersOriginDefaultBranch(t *testing.T) {
	source := newRepo(t)
	runGit(t, source, "checkout", "-q", "main")
	clone := filepath.Join(t.TempDir(), "clone")
	runGit(t, t.TempDir(), "clone", "-q", source, clone)
	runGit(t, clone, "checkout", "-q", "-b", "work")
	writeFile(t, filepath.Join(clone, "a.txt"), "edited\n")

	changes, err := Diff(t.Context(), clone, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if changes.Base != "origin/main" {
		t.Fatalf("base = %q, want origin/main", changes.Base)
	}
}

func TestDiffRefusesRepositoryWithoutBase(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "trunk")
	writeFile(t, filepath.Join(dir, "a.txt"), "x\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")

	_, err := Diff(t.Context(), dir, DefaultLimits())
	if !errors.Is(err, ErrNoBase) {
		t.Fatalf("err = %v, want ErrNoBase", err)
	}
}

func TestDiffRefusesDirectoryOutsideRepository(t *testing.T) {
	_, err := Diff(t.Context(), t.TempDir(), DefaultLimits())
	if !errors.Is(err, ErrGit) {
		t.Fatalf("err = %v, want ErrGit", err)
	}
}

func TestParseNumstatReadsRenameRecords(t *testing.T) {
	stats, err := parseNumstat("1\t2\t\x00old.txt\x00new.txt\x003\t0\tplain.txt\x00")
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 2 || stats[0].oldPath != "old.txt" || stats[0].path != "new.txt" || stats[1].path != "plain.txt" {
		t.Fatalf("stats = %+v", stats)
	}
}
