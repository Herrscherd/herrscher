package sessiongit

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

const (
	revertTracked     = "tracked.txt"
	revertCommitted   = "committed\n"
	revertZeroFinger  = "0000000000000000000000000000000000000000"
	revertOutsideBody = "outside\n"
)

func revertWith(t *testing.T, work string, seams revertSeams, path, hash string) (string, error) {
	t.Helper()
	return revert(t.Context(), Session{Name: "alpha", Dir: work}, path, hash, seams)
}

func requireRefusal(t *testing.T, err, want error) {
	t.Helper()
	refusals := []error{
		ErrRevertPath, ErrRevertGitDir, ErrRevertBadHash, ErrRevertAbsent, ErrRevertSymlink, ErrRevertSubmodule,
		ErrRevertUntracked, ErrRevertStale, ErrRevertFailed, ErrRevertUnstaged, ErrRevertUnsupportedMode,
		ErrRevertMalformedTree, ErrRevertKept, ErrRevertRestoreFailed, ErrRevertLateWrite,
	}
	for _, refusal := range refusals {
		if got := errors.Is(err, refusal); got != errors.Is(want, refusal) {
			t.Fatalf("error = %v, want only %v but errors.Is(err, %v) = %v", err, want, refusal, got)
		}
	}
}

func revertFixture(t *testing.T) string {
	t.Helper()
	work := sessiongittest.Authored(t)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), revertCommitted)
	gitenvtest.Git(t, work, "add", revertTracked)
	gitenvtest.Git(t, work, "commit", "-q", "-m", "track")
	return work
}

func revertSubFixture(t *testing.T) string {
	t.Helper()
	work := sessiongittest.Authored(t)
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, filepath.Join(work, "sub", revertTracked), revertCommitted)
	gitenvtest.Git(t, work, "add", "sub/"+revertTracked)
	gitenvtest.Git(t, work, "commit", "-q", "-m", "track")
	return work
}

func revertSwapFolder(t *testing.T, folder, moved string) {
	t.Helper()
	if err := os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folder, 0o750); err != nil {
		t.Fatal(err)
	}
}

func TestRevertRefusesAFileRemovedBeforeTheFingerprint(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	sessiongittest.WriteFile(t, file, "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeFingerprint: func(path string) {
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
}

func revertDirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func revertTempsUnder(t *testing.T, dir string) []string {
	t.Helper()
	var temps []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), revertTempPrefix) {
			temps = append(temps, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return temps
}

func TestRevertRestoresATrackedFileToItsLastCommit(t *testing.T) {
	work := revertFixture(t)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "staged\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)

	reverted, err := revertWith(t, work, revertSeams{}, revertTracked, hash)
	if err != nil {
		t.Fatal(err)
	}
	if reverted != revertTracked {
		t.Fatalf("reverted = %q, want %q", reverted, revertTracked)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(work, revertTracked)); got != revertCommitted {
		t.Fatalf("content = %q, want the last commit %q", got, revertCommitted)
	}
	if status := gitenvtest.Git(t, work, "status", "--porcelain"); status != "" {
		t.Fatalf("status after revert = %q, want clean", status)
	}
}

func TestRevertRefusesAStaleFingerprintAndLeavesTheFileIntact(t *testing.T) {
	work := revertFixture(t)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "changed again\n")

	_, err := revertWith(t, work, revertSeams{}, revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if got := sessiongittest.ReadFile(t, filepath.Join(work, revertTracked)); got != "changed again\n" {
		t.Fatalf("content = %q, the stale revert must not touch the file", got)
	}
}

func TestRevertRefusesAMalformedFingerprint(t *testing.T) {
	work := revertFixture(t)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "edited\n")

	for _, hash := range []string{"abc", strings.Repeat("z", 40), "abcd", strings.Repeat("a", 42)} {
		_, err := revertWith(t, work, revertSeams{}, revertTracked, hash)
		requireRefusal(t, err, ErrRevertBadHash)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(work, revertTracked)); got != "edited\n" {
		t.Fatalf("content = %q, a malformed fingerprint must not touch the file", got)
	}
}

func TestRevertRefusesPathsThatLeaveOrEnterGitInternals(t *testing.T) {
	work := revertFixture(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	sessiongittest.WriteFile(t, outside, revertOutsideBody)

	cases := []struct {
		name string
		path string
		want error
	}{
		{"dot-dot escape", "../secret.txt", ErrRevertPath},
		{"dot-dot inside the path", revertTracked + "/../" + revertTracked, ErrRevertPath},
		{"absolute path", outside, ErrRevertPath},
		{"git directory", ".git/config", ErrRevertGitDir},
		{"nested git directory", "sub/.git/HEAD", ErrRevertGitDir},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := revertWith(t, work, revertSeams{}, tc.path, revertZeroFinger)
			requireRefusal(t, err, tc.want)
		})
	}
	if got := sessiongittest.ReadFile(t, outside); got != revertOutsideBody {
		t.Fatalf("outside file = %q, a refused path must not touch it", got)
	}
}

func TestRevertRefusesASymbolicLinkOnThePath(t *testing.T) {
	work := revertFixture(t)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "file.txt")
	sessiongittest.WriteFile(t, outside, revertOutsideBody)

	if err := os.Symlink(outside, filepath.Join(work, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, "inside"), 0o750); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, filepath.Join(work, "inside", "file.txt"), "inside\n")
	gitenvtest.Git(t, work, "add", "link.txt", "inside/file.txt")
	gitenvtest.Git(t, work, "commit", "-q", "-m", "links")
	if err := os.RemoveAll(filepath.Join(work, "inside")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(work, "inside")); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"link.txt", "inside/file.txt"} {
		t.Run(path, func(t *testing.T) {
			_, err := revertWith(t, work, revertSeams{}, path, revertZeroFinger)
			requireRefusal(t, err, ErrRevertSymlink)
		})
	}
	if got := sessiongittest.ReadFile(t, outside); got != revertOutsideBody {
		t.Fatalf("outside file = %q, a symlinked path must not be written through", got)
	}
}

func TestRevertRefusesAnUntrackedFileAndNeverDeletesIt(t *testing.T) {
	work := revertFixture(t)
	sessiongittest.WriteFile(t, filepath.Join(work, "new.txt"), "untracked\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "new.txt")

	_, err := revertWith(t, work, revertSeams{}, "new.txt", hash)
	requireRefusal(t, err, ErrRevertUntracked)
	if got := sessiongittest.ReadFile(t, filepath.Join(work, "new.txt")); got != "untracked\n" {
		t.Fatalf("content = %q, an untracked file must not be touched", got)
	}
}

func TestRevertRefusesATrackedPathThatIsNoLongerAFile(t *testing.T) {
	work := revertFixture(t)
	if err := os.Remove(filepath.Join(work, revertTracked)); err != nil {
		t.Fatal(err)
	}

	_, err := revertWith(t, work, revertSeams{}, revertTracked, revertZeroFinger)
	requireRefusal(t, err, ErrRevertAbsent)
}

func TestRevertRefusesATrackedPathThatBecameADirectory(t *testing.T) {
	work := revertFixture(t)
	if err := os.Remove(filepath.Join(work, revertTracked)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, revertTracked), 0o750); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked, "inner.txt"), "inner\n")

	_, err := revertWith(t, work, revertSeams{}, revertTracked, revertZeroFinger)
	requireRefusal(t, err, ErrRevertAbsent)
	if got := sessiongittest.ReadFile(t, filepath.Join(work, revertTracked, "inner.txt")); got != "inner\n" {
		t.Fatalf("content = %q, a directory must not be touched", got)
	}
}

func TestRevertNeverWritesThroughACoreWorktreeRedirect(t *testing.T) {
	work := revertFixture(t)
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	neighbor := t.TempDir()
	sessiongittest.WriteFile(t, filepath.Join(neighbor, revertTracked), revertOutsideBody)
	gitenvtest.Git(t, work, "config", "core.worktree", neighbor)

	_, err := revertWith(t, work, revertSeams{}, revertTracked, hash)
	if _, redirected := errors.AsType[gitenv.WorktreeRedirectError](err); !redirected {
		t.Fatalf("error = %v, want the refusal of a redirected worktree", err)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(neighbor, revertTracked)); got != revertOutsideBody {
		t.Fatalf("outside file = %q, a revert must not write into the directory core.worktree points to", got)
	}
}

func TestRevertRefusalLeavesTheEditorsWriteAndTheStagedContentAlone(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	sessiongittest.WriteFile(t, file, "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	before := revertDirNames(t, work)
	seams := revertSeams{afterStage: func(string) { sessiongittest.WriteFile(t, file, "editor\n") }}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if got := gitenvtest.Git(t, work, "show", ":"+revertTracked); got != "staged" {
		t.Fatalf("index holds %q, a refused revert must leave the staged content", got)
	}
	if got := sessiongittest.ReadFile(t, file); got != "editor\n" {
		t.Fatalf("worktree = %q, the editor's write must survive the refused revert", got)
	}
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
	if after := revertDirNames(t, work); !slices.Equal(before, after) {
		t.Fatalf("directory entries = %v after a refusal, want %v", after, before)
	}
}

func TestRevertMovedFolderLeavesNoTemporaryFile(t *testing.T) {
	work := sessiongittest.Authored(t)
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, filepath.Join(work, "sub", revertTracked), revertCommitted)
	gitenvtest.Git(t, work, "add", "sub/"+revertTracked)
	gitenvtest.Git(t, work, "commit", "-q", "-m", "track")
	sessiongittest.WriteFile(t, filepath.Join(work, "sub", revertTracked), "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "sub/"+revertTracked)
	moved := filepath.Join(work, "moved")
	seams := revertSeams{afterStage: func(file string) {
		if err := os.Rename(filepath.Dir(file), moved); err != nil {
			t.Fatal(err)
		}
	}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if temps := revertTempsUnder(t, moved); len(temps) != 0 {
		t.Fatalf("temporary files left in the moved folder: %v", temps)
	}
}

func TestRevertRefusesAFolderMovedAndRecreatedBeforeTheReplacement(t *testing.T) {
	work := revertSubFixture(t)
	file := filepath.Join(work, "sub", revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", "sub/"+revertTracked)
	sessiongittest.WriteFile(t, file, "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "sub/"+revertTracked)
	moved := filepath.Join(work, "moved")
	seams := revertSeams{afterStage: func(string) {
		revertSwapFolder(t, filepath.Join(work, "sub"), moved)
		sessiongittest.WriteFile(t, file, "editor\n")
	}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if got := gitenvtest.Git(t, work, "show", ":sub/"+revertTracked); got != "staged" {
		t.Fatalf("index holds %q, a refused revert must not reset the index of the path", got)
	}
	if got := sessiongittest.ReadFile(t, file); got != "editor\n" {
		t.Fatalf("recreated file = %q, a refused revert must not touch it", got)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(moved, revertTracked)); got != "seen\n" {
		t.Fatalf("moved file = %q, the file named by the fingerprint must not be replaced", got)
	}
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
}

func TestRevertRefusesAFolderMovedBeforeTheRootHash(t *testing.T) {
	work := revertSubFixture(t)
	file := filepath.Join(work, "sub", revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", "sub/"+revertTracked)
	sessiongittest.WriteFile(t, file, "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "sub/"+revertTracked)
	moved := filepath.Join(work, "moved")
	seams := revertSeams{beforeRootHash: func(string) {
		sessiongittest.WriteFile(t, file, "editor\n")
		revertSwapFolder(t, filepath.Join(work, "sub"), moved)
		sessiongittest.WriteFile(t, file, "seen\n")
	}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if got := sessiongittest.ReadFile(t, filepath.Join(moved, revertTracked)); got != "editor\n" {
		t.Fatalf("moved file = %q, the editor's write must survive the refused revert", got)
	}
	if got := sessiongittest.ReadFile(t, file); got != "seen\n" {
		t.Fatalf("recreated file = %q, a refused revert must not touch it", got)
	}
	if got := gitenvtest.Git(t, work, "show", ":sub/"+revertTracked); got != "staged" {
		t.Fatalf("index holds %q, a refused revert must not reset the index of the path", got)
	}
}

func TestRevertLeavesNoTemporaryLinkWhenTheFolderMovesBeforeTheSymlink(t *testing.T) {
	work := sessiongittest.Authored(t)
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(work, "sub", "link.txt")
	if err := os.Symlink("committed-target", link); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, work, "add", "sub/link.txt")
	gitenvtest.Git(t, work, "commit", "-q", "-m", "link")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, link, "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "sub/link.txt")
	moved := filepath.Join(work, "moved")
	seams := revertSeams{beforeFill: func(string) {
		revertSwapFolder(t, filepath.Join(work, "sub"), moved)
	}}

	_, err := revertWith(t, work, seams, "sub/link.txt", hash)
	requireRefusal(t, err, ErrRevertStale)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(moved, "link.txt")); got != "seen\n" {
		t.Fatalf("moved file = %q, a refused revert must not replace it", got)
	}
}

func TestRevertUnstagedFailureReportsTheRestoredFile(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	lock := filepath.Join(work, ".git", "index.lock")
	seams := revertSeams{beforeRename: func(string) { sessiongittest.WriteFile(t, lock, "") }}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	if removeErr := os.Remove(lock); removeErr != nil {
		t.Fatal(removeErr)
	}
	requireRefusal(t, err, ErrRevertUnstaged)
	if got := sessiongittest.ReadFile(t, file); got != revertCommitted {
		t.Fatalf("content = %q, the file must be restored before the index reset fails", got)
	}
}

func TestRevertReplacesTheFileByRenameNotInPlace(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	var reader *os.File
	if runtime.GOOS != "windows" {
		reader, err = os.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { obs.LogCleanup(reader.Close()) })
	}

	if _, revertErr := revertWith(t, work, revertSeams{}, revertTracked, hash); revertErr != nil {
		t.Fatal(revertErr)
	}
	after, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Fatal("the file kept its inode: it was rewritten in place instead of replaced by rename")
	}
	if reader != nil {
		held, readErr := io.ReadAll(reader)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(held) != "edited\n" {
			t.Fatalf("a reader holding the old file sees %q, want the old content kept intact", held)
		}
	}
	if got := sessiongittest.ReadFile(t, file); got != revertCommitted {
		t.Fatalf("content = %q, want the last commit %q", got, revertCommitted)
	}
}

func TestRevertWritesTheContentGitWouldCheckOut(t *testing.T) {
	work := sessiongittest.Authored(t)
	gitenvtest.Git(t, work, "config", "core.autocrlf", "true")
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "committed\r\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	gitenvtest.Git(t, work, "commit", "-q", "-m", "track")
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)

	if _, err := revertWith(t, work, revertSeams{}, revertTracked, hash); err != nil {
		t.Fatal(err)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(work, revertTracked)); got != "committed\r\n" {
		t.Fatalf("content = %q, want the checkout form %q that git restore writes", got, "committed\r\n")
	}
}

func TestRevertRestoresASymbolicLinkOfTheLastCommit(t *testing.T) {
	work := sessiongittest.Authored(t)
	link := filepath.Join(work, "link.txt")
	if err := os.Symlink("target.txt", link); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, work, "add", "link.txt")
	gitenvtest.Git(t, work, "commit", "-q", "-m", "link")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, link, "regular\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "link.txt")

	if _, err := revertWith(t, work, revertSeams{}, "link.txt", hash); err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if target != "target.txt" {
		t.Fatalf("link target = %q, want the target of the last commit", target)
	}
	if status := gitenvtest.Git(t, work, "status", "--porcelain"); status != "" {
		t.Fatalf("status after revert = %q, want clean", status)
	}
}

func TestRevertRefusesASubmodule(t *testing.T) {
	work := sessiongittest.Authored(t)
	head := gitenvtest.Git(t, work, "rev-parse", "HEAD")
	gitenvtest.Git(t, work, "update-index", "--add", "--cacheinfo", "160000,"+head+",sub")
	gitenvtest.Git(t, work, "commit", "-q", "-m", "submodule")

	_, err := revertWith(t, work, revertSeams{}, "sub", revertZeroFinger)
	requireRefusal(t, err, ErrRevertSubmodule)
}

func TestRevertRestoresTheExecutableBitOfTheLastCommit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits")
	}
	work := sessiongittest.Authored(t)
	script := filepath.Join(work, "run.sh")
	sessiongittest.WriteFile(t, script, "run\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, work, "add", "run.sh")
	gitenvtest.Git(t, work, "commit", "-q", "-m", "script")
	sessiongittest.WriteFile(t, script, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", "run.sh")

	if _, err := revertWith(t, work, revertSeams{}, "run.sh", hash); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("mode = %v, want the executable bit of the last commit", info.Mode().Perm())
	}
	if got := sessiongittest.ReadFile(t, script); got != "run\n" {
		t.Fatalf("content = %q, want the last commit", got)
	}
}

func TestRevertTempDiscardKeepsAKeptCopy(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { obs.LogCleanup(root.Close()) }()
	folder, err := root.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	temp := newRevertTemp(root, root, dir, revertTracked, folder, revertSeams{})
	sessiongittest.WriteFile(t, filepath.Join(dir, temp.name), "kept\n")
	temp.created = true

	if kept := temp.keep(ErrRevertKept, nil); !errors.Is(kept, ErrRevertKept) {
		t.Fatalf("keep = %v, want the kept refusal", kept)
	}
	if err := temp.discard(); err != nil {
		t.Fatal(err)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(dir, temp.name)); got != "kept\n" {
		t.Fatalf("kept copy = %q, discard must not remove a kept copy", got)
	}
}
