package host

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	revertTracked     = "tracked.txt"
	revertCommitted   = "committed\n"
	revertZeroFinger  = "0000000000000000000000000000000000000000"
	revertOutsideBody = "outside\n"
)

func revertRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addVerbs(reg, sessionRevertVerb(clitext.NewMessages(), fixedLanguage(i18n.English), st)); err != nil {
		t.Fatal(err)
	}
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

func runSessionRevert(t *testing.T, st *state.State, path, hash string) (sessionRevertView, error) {
	t.Helper()
	argv := []string{nsSession, "revert", "--name=alpha", "--path=" + path, "--hash=" + hash}
	res, err := revertRegistry(t, st).Dispatch(t.Context(), argv)
	if err != nil {
		return sessionRevertView{}, err
	}
	out, err := cli.Plain(res, nil)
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

	_, err := revertRegistry(t, alphaGitState(t, state.Session{Dir: work})).Dispatch(t.Context(), argv)
	if _, ok := errors.AsType[*NotFoundError](err); !ok {
		t.Fatalf("err = %v, want a not-found refusal for the unknown session", err)
	}
}
