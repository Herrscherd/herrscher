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
	changes, err := readWhileLanding(t, dir, func() { commitNewFile(t, dir, "landed.txt") }, 1)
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
	_, err := readWhileLanding(t, dir, func() {
		counter++
		commitNewFile(t, dir, fmt.Sprintf("moving-%d.txt", counter))
	}, maxHeadReads+1)

	if !errors.Is(err, ErrHeadMoved) {
		t.Fatalf("err = %v, want ErrHeadMoved", err)
	}
}

func readWhileLanding(t *testing.T, dir string, land func(), times int) (Changes, error) {
	t.Helper()
	calls := 0
	return diffPausing(t.Context(), dir, "", DefaultLimits(), func() {
		if calls < times {
			calls++
			land()
		}
	})
}
