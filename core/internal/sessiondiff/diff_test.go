package sessiondiff

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	gitenvtest.IsolateConfig(t)
	cmd := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...)
	cmd.Env = append(
		gitenvtest.IsolatedEnv(t),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=gc.auto", "GIT_CONFIG_VALUE_0=0",
		"GIT_CONFIG_KEY_1=maintenance.auto", "GIT_CONFIG_VALUE_1=false",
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

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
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

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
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

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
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
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		writeFile(t, filepath.Join(dir, name), "seed\n")
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "seed")
	for _, name := range []string{"one.txt", "two.txt", "three.txt"} {
		writeFile(t, filepath.Join(dir, name), "seed\n"+long)
	}

	limits := Limits{FilePatchBytes: 100, TotalPatchBytes: 250, MaxFiles: defaultMaxFiles}
	changes, err := Diff(t.Context(), dir, "", limits)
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
	if changes.Totals.Added != 123 {
		t.Fatalf("totals must count every line even when patches are cut, got %+v", changes.Totals)
	}
}

func TestDiffLeavesCompleteFilesUntruncated(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "small.txt"), "tiny\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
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

	if _, err = Diff(t.Context(), dir, "", DefaultLimits()); err != nil {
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

	changes, err := Diff(t.Context(), clone, "", DefaultLimits())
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
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	_, err := Diff(t.Context(), dir, "", DefaultLimits())
	if !errors.Is(err, ErrNoBase) {
		t.Fatalf("err = %v, want ErrNoBase", err)
	}
	leftovers, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("refusal left %d scratch entries in TMPDIR", len(leftovers))
	}
}

func TestDiffRefusesDirectoryOutsideRepository(t *testing.T) {
	_, err := Diff(t.Context(), t.TempDir(), "", DefaultLimits())
	if !errors.Is(err, ErrGit) {
		t.Fatalf("err = %v, want ErrGit", err)
	}
}

func TestNumstatReadsRenameRecords(t *testing.T) {
	scanner := newNULScanner(strings.NewReader("1\t2\t\x00old.txt\x00new.txt\x003\t0\tplain.txt\x00"))
	stats, capped, err := collectRecords(scanner, defaultMaxFiles, parseNumstatRecord)
	if err != nil || capped {
		t.Fatalf("err = %v, capped = %v", err, capped)
	}
	if len(stats) != 2 || stats[0].oldPath != "old.txt" || stats[0].path != "new.txt" || stats[1].path != "plain.txt" {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestDiffWritesNothingToTheRepository(t *testing.T) {
	t.Run("dirty worktree", func(t *testing.T) {
		dir := newRepo(t)
		writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
		writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
		runGit(t, dir, "add", "new.txt")
		writeFile(t, filepath.Join(dir, "staged-then-edited.txt"), "one\n")
		runGit(t, dir, "add", "staged-then-edited.txt")
		writeFile(t, filepath.Join(dir, "staged-then-edited.txt"), "two\n")
		writeFile(t, filepath.Join(dir, "untracked.txt"), "untracked\n")
		assertDiffWritesNothing(t, dir)
	})
	t.Run("tracked file with stale stat", func(t *testing.T) {
		dir := newRepo(t)
		runGit(t, dir, "checkout", "-q", "main")
		writeFile(t, filepath.Join(dir, "stale.txt"), "same\n")
		runGit(t, dir, "add", "stale.txt")
		runGit(t, dir, "commit", "-q", "-m", "stale")
		runGit(t, dir, "checkout", "-q", "-B", "session/x")
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(filepath.Join(dir, "stale.txt"), later, later); err != nil {
			t.Fatal(err)
		}
		assertDiffWritesNothing(t, dir)
	})
}

func assertDiffWritesNothing(t *testing.T, dir string) {
	t.Helper()
	before := repositorySnapshot(t, dir)
	if _, err := Diff(t.Context(), dir, "", DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	after := repositorySnapshot(t, dir)
	if before != after {
		t.Fatalf("repository changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func repositorySnapshot(t *testing.T, dir string) string {
	t.Helper()
	indexBytes, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	var objects []string
	walkErr := filepath.WalkDir(filepath.Join(dir, ".git", "objects"), func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		objects = append(objects, path)
		return nil
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	return strings.Join([]string{
		"index:" + string(indexBytes),
		"objects:" + strings.Join(objects, "\n"),
		"refs:" + runGit(t, dir, "for-each-ref", "--format=%(refname) %(objectname)"),
		"head:" + runGit(t, dir, "rev-parse", "HEAD"),
	}, "\n--\n")
}

func TestDiffIgnoresUserColorAndExternalDiffConfig(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "config", "color.ui", "always")
	runGit(t, dir, "config", "color.diff", "always")
	runGit(t, dir, "config", "diff.external", "false")
	marker := filepath.Join(t.TempDir(), "textconv-ran")
	runGit(t, dir, "config", "diff.a.textconv", "sh -c 'touch \""+marker+"\"; cat \"$1\"' -")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "a.txt diff=a\n*.bin diff=a\n")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nchanged\n")
	writeFile(t, filepath.Join(dir, "x.bin"), "raw\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(marker); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the user's textconv filter ran (marker state: %v)", statErr)
	}
	a := fileNamed(t, changes, "a.txt")
	if strings.Contains(a.Patch, "\x1b[") || !strings.Contains(a.Patch, "+changed") {
		t.Fatalf("patch = %q", a.Patch)
	}
	if a.Added != 1 {
		t.Fatalf("added = %d", a.Added)
	}
	bin := fileNamed(t, changes, "x.bin")
	if !strings.Contains(bin.Patch, "+raw") || strings.Contains(bin.Patch, "+RAW") {
		t.Fatalf("untracked textconv applied, patch = %q", bin.Patch)
	}
}

func TestDiffCapsTheFileCountAndMarksTruncation(t *testing.T) {
	dir := newRepo(t)
	for _, name := range []string{"f1.txt", "f2.txt", "f3.txt"} {
		writeFile(t, filepath.Join(dir, name), "x\n")
	}

	changes, err := Diff(t.Context(), dir, "", Limits{FilePatchBytes: defaultFilePatchBytes, TotalPatchBytes: defaultTotalPatchBytes, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Files) != 2 || !changes.Truncated {
		t.Fatalf("files = %d, truncated = %v", len(changes.Files), changes.Truncated)
	}
	if changes.Totals.Files != 2 {
		t.Fatalf("totals = %+v", changes.Totals)
	}
}

func TestDiffCapAtExactCountIsNotTruncated(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "f1.txt"), "x\n")
	writeFile(t, filepath.Join(dir, "f2.txt"), "x\n")

	changes, err := Diff(t.Context(), dir, "", Limits{FilePatchBytes: defaultFilePatchBytes, TotalPatchBytes: defaultTotalPatchBytes, MaxFiles: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Files) != 2 || changes.Truncated {
		t.Fatalf("files = %d, truncated = %v", len(changes.Files), changes.Truncated)
	}
}

func TestDiffNeverReadsAnUntrackedFileBeyondTheFileBound(t *testing.T) {
	dir := newRepo(t)
	huge := strings.Repeat("x", 4096)
	writeFile(t, filepath.Join(dir, "huge.txt"), huge)

	changes, err := Diff(t.Context(), dir, "", Limits{FilePatchBytes: 1024, TotalPatchBytes: defaultTotalPatchBytes, MaxFiles: defaultMaxFiles})
	if err != nil {
		t.Fatal(err)
	}
	file := fileNamed(t, changes, "huge.txt")
	if !file.Truncated || file.Patch != "" || file.Added != 0 {
		t.Fatalf("huge = %+v", file)
	}
	if !changes.Truncated {
		t.Fatal("top level not truncated")
	}
}

func TestDiffDoesNotOpenAnUntrackedFileBeyondTheFileBound(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file modes do not deny reads on this system")
	}
	dir := newRepo(t)
	sealed := filepath.Join(dir, "sealed.txt")
	writeFile(t, sealed, strings.Repeat("x", 4096))
	if err := os.Chmod(sealed, 0); err != nil {
		t.Fatal(err)
	}
	changes, err := Diff(t.Context(), dir, "", Limits{FilePatchBytes: 1024, TotalPatchBytes: defaultTotalPatchBytes, MaxFiles: defaultMaxFiles})
	if err != nil {
		t.Fatalf("Diff opened an untracked file beyond its bound: %v", err)
	}
	file := fileNamed(t, changes, "sealed.txt")
	if !file.Truncated || file.Patch != "" {
		t.Fatalf("sealed = %+v", file)
	}
}

func TestDiffSpawnsNoNoIndexDiffForAnUntrackedFileWithoutBudget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git spy is a POSIX shell script")
	}
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(dir, "new.txt"), "new\n")
	logPath := installGitSpy(t)

	changes, err := Diff(t.Context(), dir, "", Limits{FilePatchBytes: defaultFilePatchBytes, TotalPatchBytes: 1, MaxFiles: 1000})
	if err != nil {
		t.Fatal(err)
	}
	added := fileNamed(t, changes, "new.txt")
	if !added.Truncated || added.Patch != "" {
		t.Fatalf("new.txt = %+v", added)
	}
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(calls), "--no-index") {
		t.Fatalf("git diff --no-index spawned without budget:\n%s", calls)
	}
}

func installGitSpy(t *testing.T) string {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "git-calls.log")
	if err := os.WriteFile(logPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$*\" >> \"$SESSIONDIFF_GIT_LOG\"\nexec \"" + gitPath + "\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SESSIONDIFF_GIT_LOG", logPath)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}
