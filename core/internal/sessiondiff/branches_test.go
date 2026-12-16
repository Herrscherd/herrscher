package sessiondiff

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
)

func TestResolveBaseRefusesAnOriginHeadThatNamesNoCommitInsteadOfFallingBack(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	runGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")

	base, err := ResolveBase(t.Context(), dir)
	if !errors.Is(err, ErrStaleBase) {
		t.Fatalf("base = %q, err = %v, want ErrStaleBase", base, err)
	}
}

func TestResolveBaseRefusesAnOriginHeadThatLooksLikeAFlagWithoutProbingGit(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "update-ref", "refs/heads/--output=evil", "refs/heads/main")
	runGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/heads/--output=evil")

	base, err := ResolveBase(t.Context(), dir)
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("base = %q, err = %v, want gitref.ErrLooksLikeFlag", base, err)
	}
}

func TestLocalBranchesComparesAgainstBaseNamedWithPrintfCharacters(t *testing.T) {
	dir := newRepo(t)
	odd := "origin/we%ird)%(refname)"
	runGit(t, dir, "update-ref", "refs/remotes/"+odd, "refs/heads/main")
	runGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/"+odd)
	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, filepath.Join(dir, "b.txt"), "x\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "next")

	base, err := ResolveBase(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if base != odd {
		t.Fatalf("base = %q, want %q", base, odd)
	}
	branches, truncated, err := LocalBranches(t.Context(), dir, base)
	if err != nil {
		t.Fatal(err)
	}
	if truncated {
		t.Fatal("truncated = true for two branches")
	}
	for _, b := range branches {
		if !b.Compared {
			t.Fatalf("branch %s not compared against %q", b.Name, base)
		}
	}
}

func TestLocalBranchesFormatsTheResolvedCommitNotTheBaseName(t *testing.T) {
	dir := newRepo(t)
	odd := "origin/we%ird)%(refname)"
	runGit(t, dir, "update-ref", "refs/remotes/"+odd, "refs/heads/main")
	commit := strings.TrimSpace(runGit(t, dir, "rev-parse", "refs/heads/main"))

	var formatted []string
	original := aheadBehindAtom
	aheadBehindAtom = func(arg string) string {
		formatted = append(formatted, arg)
		return original(arg)
	}
	t.Cleanup(func() { aheadBehindAtom = original })

	if _, _, err := LocalBranches(t.Context(), dir, odd); err != nil {
		t.Fatal(err)
	}
	if len(formatted) == 0 {
		t.Fatal("the ahead-behind atom was never formatted")
	}
	for _, arg := range formatted {
		if arg != commit {
			t.Fatalf("atom formatted with %q, want the resolved commit %q", arg, commit)
		}
	}
}

func TestLocalBranchesFallsBackToRevListWhenAheadBehindIsUnavailable(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "checkout", "-q", "main")
	runGit(t, dir, "branch", "feat")
	writeFile(t, filepath.Join(dir, "b.txt"), "x\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "next")

	atom, atomTruncated, err := LocalBranches(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}

	original := aheadBehindAtom
	aheadBehindAtom = func(string) string { return "%(no-such-atom)" }
	t.Cleanup(func() { aheadBehindAtom = original })

	fallback, fallbackTruncated, err := LocalBranches(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if fallbackTruncated != atomTruncated {
		t.Fatalf("truncated = %v, want %v", fallbackTruncated, atomTruncated)
	}
	if fmt.Sprint(fallback) != fmt.Sprint(atom) {
		t.Fatalf("fallback = %+v, want %+v", fallback, atom)
	}
}

func TestLocalBranchesCountsBehindWhenBaseMovedAfterBranchCreation(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "checkout", "-q", "main")
	runGit(t, dir, "branch", "feat")
	writeFile(t, filepath.Join(dir, "b.txt"), "x\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "next")

	branches, _, err := LocalBranches(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	feat := findBranch(t, branches, "feat")
	if feat.Behind != 1 || feat.Ahead != 0 || !feat.IsMerged() {
		t.Fatalf("feat = %+v, want behind 1, ahead 0, merged", feat)
	}
}

func TestLocalBranchesCapsTheListAndMarksTruncation(t *testing.T) {
	dir := newRepo(t)
	var script strings.Builder
	for i := range maxLocalBranches + 1 {
		fmt.Fprintf(&script, "create refs/heads/b%04d HEAD\n", i)
	}
	runGitStdin(t, dir, script.String(), "update-ref", "--stdin")

	branches, truncated, err := LocalBranches(t.Context(), dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !truncated {
		t.Fatal("truncated = false for more than the cap")
	}
	if len(branches) != maxLocalBranches {
		t.Fatalf("len = %d, want %d", len(branches), maxLocalBranches)
	}
}

func findBranch(t *testing.T, branches []LocalBranch, name string) LocalBranch {
	t.Helper()
	for _, b := range branches {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("branch %s missing from %+v", name, branches)
	return LocalBranch{}
}

func runGitStdin(t *testing.T, dir, input string, args ...string) {
	t.Helper()
	gitenvtest.IsolateConfig(t)
	cmd := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...)
	cmd.Env = gitenvtest.IsolatedEnv(t)
	cmd.Stdin = strings.NewReader(input)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
