package host

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	revertTracked     = "tracked.txt"
	revertCommitted   = "committed\n"
	revertZeroFinger  = "0000000000000000000000000000000000000000"
	revertOutsideBody = "outside\n"
)

func revertRegistry(t *testing.T, st *state.State, seams revertSeams) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return revertVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st, seams)
	})
	return reg
}

func revertFixture(t *testing.T) string {
	t.Helper()
	work := commitFixture(t)
	writeFile(t, filepath.Join(work, revertTracked), revertCommitted)
	gitIn(t.Context(), t, work, "add", revertTracked)
	gitIn(t.Context(), t, work, "commit", "-q", "-m", "track")
	return work
}

func revertSubFixture(t *testing.T) string {
	t.Helper()
	work := commitFixture(t)
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(work, "sub", revertTracked), revertCommitted)
	gitIn(t.Context(), t, work, "add", "sub/"+revertTracked)
	gitIn(t.Context(), t, work, "commit", "-q", "-m", "track")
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

func runSessionRevert(t *testing.T, st *state.State, path, hash string) (sessionRevertView, error) {
	t.Helper()
	return runSessionRevertWith(t, st, revertSeams{}, path, hash)
}

func runSessionRevertWith(t *testing.T, st *state.State, seams revertSeams, path, hash string) (sessionRevertView, error) {
	t.Helper()
	argv := []string{nsSession, "revert", "--name=alpha", "--path=" + path, "--hash=" + hash}
	res, err := revertRegistry(t, st, seams).Dispatch(t.Context(), argv)
	if err != nil {
		return sessionRevertView{}, err
	}
	out, err := renderResult(res, true)
	if err != nil {
		t.Fatal(err)
	}
	var view sessionRevertView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func requireRevertRefusal(t *testing.T, err error, key clitext.Key, path string) {
	t.Helper()
	if err == nil {
		t.Fatal("revert succeeded, want a refusal")
	}
	text, textErr := clitext.NewMessages().Text(i18n.English, key, clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: path})
	if textErr != nil {
		t.Fatal(textErr)
	}
	if err.Error() != text {
		t.Fatalf("error = %q, want %q", err.Error(), text)
	}
}

func readRevertFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestSessionRevertRefusesAFileRemovedBeforeTheFingerprint(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeFingerprint: func(path string) {
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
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

func TestSessionRevertRestoresATrackedFileToItsLastCommit(t *testing.T) {
	work := revertFixture(t)
	writeFile(t, filepath.Join(work, revertTracked), "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, filepath.Join(work, revertTracked), "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)

	view, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, hash)
	if err != nil {
		t.Fatal(err)
	}
	if view.Session != "alpha" || view.Path != revertTracked {
		t.Fatalf("view = %+v", view)
	}
	if got := readRevertFile(t, filepath.Join(work, revertTracked)); got != revertCommitted {
		t.Fatalf("content = %q, want the last commit %q", got, revertCommitted)
	}
	if status := gitOutput(t, work, "status", "--porcelain"); status != "" {
		t.Fatalf("status after revert = %q, want clean", status)
	}
}

func TestSessionRevertRefusesAStaleFingerprintAndLeavesTheFileIntact(t *testing.T) {
	work := revertFixture(t)
	writeFile(t, filepath.Join(work, revertTracked), "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	writeFile(t, filepath.Join(work, revertTracked), "changed again\n")

	_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	if got := readRevertFile(t, filepath.Join(work, revertTracked)); got != "changed again\n" {
		t.Fatalf("content = %q, the stale revert must not touch the file", got)
	}
}

func TestSessionRevertRefusesAMalformedFingerprint(t *testing.T) {
	work := revertFixture(t)
	writeFile(t, filepath.Join(work, revertTracked), "edited\n")

	for _, hash := range []string{"abc", strings.Repeat("z", 40), "abcd", strings.Repeat("a", 42)} {
		_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, hash)
		requireRevertRefusal(t, err, clitext.SessionRevertBadHash, revertTracked)
	}
	if got := readRevertFile(t, filepath.Join(work, revertTracked)); got != "edited\n" {
		t.Fatalf("content = %q, a malformed fingerprint must not touch the file", got)
	}
}

func TestSessionRevertRefusesPathsThatLeaveOrEnterGitInternals(t *testing.T) {
	work := revertFixture(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	writeFile(t, outside, revertOutsideBody)

	cases := []struct {
		name string
		path string
		want clitext.Key
	}{
		{"dot-dot escape", "../secret.txt", clitext.SessionRevertBadPath},
		{"dot-dot inside the path", revertTracked + "/../" + revertTracked, clitext.SessionRevertBadPath},
		{"absolute path", outside, clitext.SessionRevertBadPath},
		{"git directory", ".git/config", clitext.SessionRevertGitDir},
		{"nested git directory", "sub/.git/HEAD", clitext.SessionRevertGitDir},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), tc.path, revertZeroFinger)
			requireRevertRefusal(t, err, tc.want, tc.path)
		})
	}
	if got := readRevertFile(t, outside); got != revertOutsideBody {
		t.Fatalf("outside file = %q, a refused path must not touch it", got)
	}
}

func TestSessionRevertRefusesASymbolicLinkOnThePath(t *testing.T) {
	work := revertFixture(t)
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "file.txt")
	writeFile(t, outside, revertOutsideBody)
	ctx := t.Context()

	if err := os.Symlink(outside, filepath.Join(work, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, "inside"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(work, "inside", "file.txt"), "inside\n")
	gitIn(ctx, t, work, "add", "link.txt", "inside/file.txt")
	gitIn(ctx, t, work, "commit", "-q", "-m", "links")
	if err := os.RemoveAll(filepath.Join(work, "inside")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(work, "inside")); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"link.txt", "inside/file.txt"} {
		t.Run(path, func(t *testing.T) {
			_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), path, revertZeroFinger)
			requireRevertRefusal(t, err, clitext.SessionRevertSymlink, path)
		})
	}
	if got := readRevertFile(t, outside); got != revertOutsideBody {
		t.Fatalf("outside file = %q, a symlinked path must not be written through", got)
	}
}

func TestSessionRevertRefusesAnUntrackedFileAndNeverDeletesIt(t *testing.T) {
	work := revertFixture(t)
	writeFile(t, filepath.Join(work, "new.txt"), "untracked\n")
	hash := gitOutput(t, work, "hash-object", "--", "new.txt")

	_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), "new.txt", hash)
	requireRevertRefusal(t, err, clitext.SessionRevertUntracked, "new.txt")
	if got := readRevertFile(t, filepath.Join(work, "new.txt")); got != "untracked\n" {
		t.Fatalf("content = %q, an untracked file must not be touched", got)
	}
}

func TestSessionRevertRefusesATrackedPathThatIsNoLongerAFile(t *testing.T) {
	work := revertFixture(t)
	if err := os.Remove(filepath.Join(work, revertTracked)); err != nil {
		t.Fatal(err)
	}

	_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, revertZeroFinger)
	requireRevertRefusal(t, err, clitext.SessionRevertAbsent, revertTracked)
}

func TestSessionRevertRefusesATrackedPathThatBecameADirectory(t *testing.T) {
	work := revertFixture(t)
	if err := os.Remove(filepath.Join(work, revertTracked)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, revertTracked), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(work, revertTracked, "inner.txt"), "inner\n")

	_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, revertZeroFinger)
	requireRevertRefusal(t, err, clitext.SessionRevertAbsent, revertTracked)
	if got := readRevertFile(t, filepath.Join(work, revertTracked, "inner.txt")); got != "inner\n" {
		t.Fatalf("content = %q, a directory must not be touched", got)
	}
}

func TestSessionRevertNeverWritesThroughACoreWorktreeRedirect(t *testing.T) {
	work := revertFixture(t)
	writeFile(t, filepath.Join(work, revertTracked), "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	neighbor := t.TempDir()
	writeFile(t, filepath.Join(neighbor, revertTracked), revertOutsideBody)
	gitIn(t.Context(), t, work, "config", "core.worktree", neighbor)

	_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, hash)
	want, textErr := clitext.NewMessages().Text(i18n.English, clitext.GitWorktreeRefused, nil)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if got := readRevertFile(t, filepath.Join(neighbor, revertTracked)); got != revertOutsideBody {
		t.Fatalf("outside file = %q, a revert must not write into the directory core.worktree points to", got)
	}
}

func TestSessionRevertRefusesAnUnknownSession(t *testing.T) {
	work := revertFixture(t)
	argv := []string{nsSession, "revert", "--name=ghost", "--path=" + revertTracked, "--hash=" + revertZeroFinger}

	_, err := revertRegistry(t, alphaGitState(t, state.Session{Dir: work}), revertSeams{}).Dispatch(t.Context(), argv)
	if _, ok := errors.AsType[*NotFoundError](err); !ok {
		t.Fatalf("err = %v, want a not-found refusal for the unknown session", err)
	}
}

func TestSessionRevertRefusalLeavesTheEditorsWriteAndTheStagedContentAlone(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	before := revertDirNames(t, work)
	seams := revertSeams{afterStage: func(string) { writeFile(t, file, "editor\n") }}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	if got := gitOutput(t, work, "show", ":"+revertTracked); got != "staged" {
		t.Fatalf("index holds %q, a refused revert must leave the staged content", got)
	}
	if got := readRevertFile(t, file); got != "editor\n" {
		t.Fatalf("worktree = %q, the editor's write must survive the refused revert", got)
	}
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
	if after := revertDirNames(t, work); !slices.Equal(before, after) {
		t.Fatalf("directory entries = %v after a refusal, want %v", after, before)
	}
}

func TestSessionRevertMovedFolderLeavesNoTemporaryFile(t *testing.T) {
	work := commitFixture(t)
	ctx := t.Context()
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(work, "sub", revertTracked), revertCommitted)
	gitIn(ctx, t, work, "add", "sub/"+revertTracked)
	gitIn(ctx, t, work, "commit", "-q", "-m", "track")
	writeFile(t, filepath.Join(work, "sub", revertTracked), "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", "sub/"+revertTracked)
	moved := filepath.Join(work, "moved")
	seams := revertSeams{afterStage: func(file string) {
		if err := os.Rename(filepath.Dir(file), moved); err != nil {
			t.Fatal(err)
		}
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, "sub/"+revertTracked)
	if temps := revertTempsUnder(t, moved); len(temps) != 0 {
		t.Fatalf("temporary files left in the moved folder: %v", temps)
	}
}

func TestSessionRevertRefusesAFolderMovedAndRecreatedBeforeTheReplacement(t *testing.T) {
	work := revertSubFixture(t)
	file := filepath.Join(work, "sub", revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", "sub/"+revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", "sub/"+revertTracked)
	moved := filepath.Join(work, "moved")
	seams := revertSeams{afterStage: func(string) {
		revertSwapFolder(t, filepath.Join(work, "sub"), moved)
		writeFile(t, file, "editor\n")
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, "sub/"+revertTracked)
	if got := gitOutput(t, work, "show", ":sub/"+revertTracked); got != "staged" {
		t.Fatalf("index holds %q, a refused revert must not reset the index of the path", got)
	}
	if got := readRevertFile(t, file); got != "editor\n" {
		t.Fatalf("recreated file = %q, a refused revert must not touch it", got)
	}
	if got := readRevertFile(t, filepath.Join(moved, revertTracked)); got != "seen\n" {
		t.Fatalf("moved file = %q, the file named by the fingerprint must not be replaced", got)
	}
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
}

func TestSessionRevertRefusesAFolderMovedBeforeTheRootHash(t *testing.T) {
	work := revertSubFixture(t)
	file := filepath.Join(work, "sub", revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", "sub/"+revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", "sub/"+revertTracked)
	moved := filepath.Join(work, "moved")
	seams := revertSeams{beforeRootHash: func(string) {
		writeFile(t, file, "editor\n")
		revertSwapFolder(t, filepath.Join(work, "sub"), moved)
		writeFile(t, file, "seen\n")
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, "sub/"+revertTracked)
	if got := readRevertFile(t, filepath.Join(moved, revertTracked)); got != "editor\n" {
		t.Fatalf("moved file = %q, the editor's write must survive the refused revert", got)
	}
	if got := readRevertFile(t, file); got != "seen\n" {
		t.Fatalf("recreated file = %q, a refused revert must not touch it", got)
	}
	if got := gitOutput(t, work, "show", ":sub/"+revertTracked); got != "staged" {
		t.Fatalf("index holds %q, a refused revert must not reset the index of the path", got)
	}
}

func TestSessionRevertLeavesNoTemporaryLinkWhenTheFolderMovesBeforeTheSymlink(t *testing.T) {
	work := commitFixture(t)
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(work, "sub", "link.txt")
	if err := os.Symlink("committed-target", link); err != nil {
		t.Fatal(err)
	}
	gitIn(t.Context(), t, work, "add", "sub/link.txt")
	gitIn(t.Context(), t, work, "commit", "-q", "-m", "link")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	writeFile(t, link, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", "sub/link.txt")
	moved := filepath.Join(work, "moved")
	seams := revertSeams{beforeFill: func(string) {
		revertSwapFolder(t, filepath.Join(work, "sub"), moved)
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/link.txt", hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, "sub/link.txt")
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
	if got := readRevertFile(t, filepath.Join(moved, "link.txt")); got != "seen\n" {
		t.Fatalf("moved file = %q, a refused revert must not replace it", got)
	}
}

func TestSessionRevertUnstagedFailureReportsTheRestoredFile(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	lock := filepath.Join(work, ".git", "index.lock")
	seams := revertSeams{beforeRename: func(string) { writeFile(t, lock, "") }}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	if removeErr := os.Remove(lock); removeErr != nil {
		t.Fatal(removeErr)
	}
	requireRevertRefusal(t, err, clitext.SessionRevertUnstaged, revertTracked)
	if got := readRevertFile(t, file); got != revertCommitted {
		t.Fatalf("content = %q, the file must be restored before the index reset fails", got)
	}
}

func TestSessionRevertReplacesTheFileByRenameNotInPlace(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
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

	if _, revertErr := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, hash); revertErr != nil {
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
	if got := readRevertFile(t, file); got != revertCommitted {
		t.Fatalf("content = %q, want the last commit %q", got, revertCommitted)
	}
}

func TestSessionRevertWritesTheContentGitWouldCheckOut(t *testing.T) {
	work := commitFixture(t)
	ctx := t.Context()
	gitIn(ctx, t, work, "config", "core.autocrlf", "true")
	writeFile(t, filepath.Join(work, revertTracked), "committed\r\n")
	gitIn(ctx, t, work, "add", revertTracked)
	gitIn(ctx, t, work, "commit", "-q", "-m", "track")
	writeFile(t, filepath.Join(work, revertTracked), "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)

	if _, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), revertTracked, hash); err != nil {
		t.Fatal(err)
	}
	if got := readRevertFile(t, filepath.Join(work, revertTracked)); got != "committed\r\n" {
		t.Fatalf("content = %q, want the checkout form %q that git restore writes", got, "committed\r\n")
	}
}

func TestSessionRevertRestoresASymbolicLinkOfTheLastCommit(t *testing.T) {
	work := commitFixture(t)
	ctx := t.Context()
	link := filepath.Join(work, "link.txt")
	if err := os.Symlink("target.txt", link); err != nil {
		t.Fatal(err)
	}
	gitIn(ctx, t, work, "add", "link.txt")
	gitIn(ctx, t, work, "commit", "-q", "-m", "link")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	writeFile(t, link, "regular\n")
	hash := gitOutput(t, work, "hash-object", "--", "link.txt")

	if _, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), "link.txt", hash); err != nil {
		t.Fatal(err)
	}
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if target != "target.txt" {
		t.Fatalf("link target = %q, want the target of the last commit", target)
	}
	if status := gitOutput(t, work, "status", "--porcelain"); status != "" {
		t.Fatalf("status after revert = %q, want clean", status)
	}
}

func TestSessionRevertRefusesASubmodule(t *testing.T) {
	work := commitFixture(t)
	ctx := t.Context()
	head := gitOutput(t, work, "rev-parse", "HEAD")
	gitIn(ctx, t, work, "update-index", "--add", "--cacheinfo", "160000,"+head+",sub")
	gitIn(ctx, t, work, "commit", "-q", "-m", "submodule")

	_, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), "sub", revertZeroFinger)
	requireRevertRefusal(t, err, clitext.SessionRevertSubmodule, "sub")
}

func TestSessionRevertRestoresTheExecutableBitOfTheLastCommit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits")
	}
	work := commitFixture(t)
	ctx := t.Context()
	script := filepath.Join(work, "run.sh")
	writeFile(t, script, "run\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(ctx, t, work, "add", "run.sh")
	gitIn(ctx, t, work, "commit", "-q", "-m", "script")
	writeFile(t, script, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", "run.sh")

	if _, err := runSessionRevert(t, alphaGitState(t, state.Session{Dir: work}), "run.sh", hash); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(script)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("mode = %v, want the executable bit of the last commit", info.Mode().Perm())
	}
	if got := readRevertFile(t, script); got != "run\n" {
		t.Fatalf("content = %q, want the last commit", got)
	}
}

func TestSessionRevertKeptFailureKeepsItsOwnKeyAndTempParam(t *testing.T) {
	messages := clitext.NewMessages()
	target := sessionGitTarget{name: "alpha", language: i18n.English, params: clitext.Params{clitext.ParamName: "alpha"}}
	const temp = ".herrscher-revert-example"
	const path = "sub/" + revertTracked
	cases := []struct {
		name string
		key  clitext.Key
		err  revertKeptError
	}{
		{"kept", clitext.SessionRevertKept, revertKeptError{sentinel: errSessionRevertKept, temp: temp}},
		{"restore failed", clitext.SessionRevertRestoreFailed, revertKeptError{sentinel: errSessionRevertRestoreFailed, cause: errSessionRevertFailed, temp: temp}},
		{"late write over a stale folder", clitext.SessionRevertLateWrite, revertKeptError{sentinel: errSessionRevertLateWrite, cause: errSessionRevertStale, temp: temp}},
		{"late write over a missing file", clitext.SessionRevertLateWrite, revertKeptError{sentinel: errSessionRevertLateWrite, cause: fs.ErrNotExist, temp: temp}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := revertFailureParams(target, path, tc.err)
			got := localizeFailure(messages, target.language, params, tc.err, sessionRevertFailures())
			want, textErr := messages.Text(target.language, tc.key, clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: path, clitext.ParamTemp: temp})
			if textErr != nil {
				t.Fatal(textErr)
			}
			if got == nil || got.Error() != want {
				t.Fatalf("error = %v, want %q", got, want)
			}
		})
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
	writeFile(t, filepath.Join(dir, temp.name), "kept\n")
	temp.created = true

	if kept := temp.keep(errSessionRevertKept, nil); !errors.Is(kept, errSessionRevertKept) {
		t.Fatalf("keep = %v, want the kept refusal", kept)
	}
	if err := temp.discard(); err != nil {
		t.Fatal(err)
	}
	if got := readRevertFile(t, filepath.Join(dir, temp.name)); got != "kept\n" {
		t.Fatalf("kept copy = %q, discard must not remove a kept copy", got)
	}
}
