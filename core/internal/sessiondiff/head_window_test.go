package sessiondiff

import (
	"errors"
	"fmt"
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

func TestDiffReadsAgainWhenACommitLandsDuringTheRead(t *testing.T) {
	dir := newRepo(t)
	commitNewFile(t, dir, "first.txt")
	restore := landCommitDuringRead(t, func() { commitNewFile(t, dir, "landed.txt") }, 1)
	defer restore()

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}

	head := headOfRepo(t, dir)
	if changes.HeadSHA != head || changes.Head != head {
		t.Fatalf("head = %q, headSha = %q, want the landed commit %q", changes.Head, changes.HeadSHA, head)
	}
	fileNamed(t, changes, "landed.txt")
}

func TestDiffRefusesWhenHeadKeepsMovingDuringEveryRead(t *testing.T) {
	dir := newRepo(t)
	commitNewFile(t, dir, "first.txt")
	counter := 0
	restore := landCommitDuringRead(t, func() {
		counter++
		commitNewFile(t, dir, fmt.Sprintf("moving-%d.txt", counter))
	}, maxHeadReads+1)
	defer restore()

	_, err := Diff(t.Context(), dir, "", DefaultLimits())

	if !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("err = %v, want ErrHeadMoved", err)
	}
}

func landCommitDuringRead(t *testing.T, land func(), times int) func() {
	t.Helper()
	previous := betweenReads
	calls := 0
	betweenReads = func() {
		if calls < times {
			calls++
			land()
		}
	}
	return func() { betweenReads = previous }
}
