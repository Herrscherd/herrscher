package sessiondiff

import (
	"path/filepath"
	"strings"
	"testing"
)

func headOfRepo(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))
}

func commitNewFile(t *testing.T, dir, name string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, name), name+"\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", name)
}

func TestDiffGivesTheHeadSHAOfACleanWorktreeInTheDiffAndTheSummary(t *testing.T) {
	dir := newRepo(t)
	commitNewFile(t, dir, "work.txt")
	head := headOfRepo(t, dir)

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	summary, err := Summarize(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}

	if changes.HeadSHA != head || changes.Head != head {
		t.Fatalf("Diff head = %q, headSha = %q, want %q", changes.Head, changes.HeadSHA, head)
	}
	if summary.HeadSHA != head {
		t.Fatalf("Summarize headSha = %q, want %q", summary.HeadSHA, head)
	}
}

func TestDiffOmitsTheHeadSHAWhenATrackedFileHasUncommittedChanges(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nthree\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}

	if changes.HeadSHA != "" {
		t.Fatalf("headSha = %q with an uncommitted change, want none", changes.HeadSHA)
	}
	if changes.Head != headOfRepo(t, dir) {
		t.Fatalf("head = %q, want the HEAD the diff was read at", changes.Head)
	}
}

func TestDiffOmitsTheHeadSHAWhenOnlyAnUntrackedFileIsChanged(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, filepath.Join(dir, "fresh.txt"), "untracked\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}

	if changes.HeadSHA != "" {
		t.Fatalf("headSha = %q with an untracked file, want none", changes.HeadSHA)
	}
}

func TestCommitChangesReadOnlyTheCommitsAndNotTheWorktree(t *testing.T) {
	dir := newRepo(t)
	commitNewFile(t, dir, "work.txt")
	head := headOfRepo(t, dir)
	base, err := resolveBase(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	mergeBase, err := mergeBaseOf(t.Context(), dir, head, base)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nthree\n")

	changes, err := readCommitChanges(t.Context(), dir, base, mergeBase, head, DefaultLimits(), true)
	if err != nil {
		t.Fatal(err)
	}

	fileNamed(t, changes, "work.txt")
	for _, file := range changes.Files {
		if file.Path == "a.txt" {
			t.Fatalf("a.txt changed after the head was read appears in the commit diff: %+v", file)
		}
	}
	if changes.HeadSHA != head || changes.Head != head {
		t.Fatalf("head = %q, headSha = %q, want %q", changes.Head, changes.HeadSHA, head)
	}
}

func TestDiffOmitsTheHeadSHAWhenTheUserHidesUntrackedFiles(t *testing.T) {
	dir := newRepo(t)
	runGit(t, dir, "config", "status.showUntrackedFiles", "no")
	writeFile(t, filepath.Join(dir, "fresh.txt"), "untracked\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}

	if changes.HeadSHA != "" {
		t.Fatalf("headSha = %q with an untracked file hidden by the user's git config, want none", changes.HeadSHA)
	}
	fileNamed(t, changes, "fresh.txt")
}
