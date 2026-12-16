package sessiondiff

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/gitref"
)

const (
	firstCommitDate  = "2026-12-01T10:00:00+01:00"
	secondCommitDate = "2026-12-02T09:30:00+01:00"
	thirdCommitDate  = "2026-12-03T08:00:00+01:00"
)

func revOf(t *testing.T, dir, rev string) string {
	t.Helper()
	return strings.TrimSpace(runGit(t, dir, "rev-parse", rev))
}

func commitOn(t *testing.T, dir, file, subject, author, date string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, file), subject+"\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", subject, "--author="+author, "--date="+date)
}

func branchWithTwoCommits(t *testing.T) string {
	t.Helper()
	dir := newRepo(t)
	commitOn(t, dir, "b.txt", "first change", "Grace Hopper <grace@example.invalid>", firstCommitDate)
	commitOn(t, dir, "c.txt", "second change", "Ada Lovelace <ada@example.invalid>", secondCommitDate)
	return dir
}

func TestCommitsListsTheBranchCommitsNewestFirst(t *testing.T) {
	dir := branchWithTwoCommits(t)
	ctx := t.Context()

	list, err := Commits(ctx, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if list.Base != "main" {
		t.Fatalf("Base = %q, want main", list.Base)
	}
	if list.Head != revOf(t, dir, "HEAD") || list.MergeBase != revOf(t, dir, "main") {
		t.Fatalf("Head = %q MergeBase = %q", list.Head, list.MergeBase)
	}
	if list.Total != 2 || list.Truncated || len(list.Commits) != 2 {
		t.Fatalf("Total = %d Truncated = %v commits = %d, want 2 false 2", list.Total, list.Truncated, len(list.Commits))
	}
	newest, oldest := list.Commits[0], list.Commits[1]
	if newest.Subject != "second change" || oldest.Subject != "first change" {
		t.Fatalf("subjects = %q, %q, want newest first", newest.Subject, oldest.Subject)
	}
	if newest.Author != "Ada Lovelace" {
		t.Fatalf("Author = %q, want the author name without the address", newest.Author)
	}
	want, err := time.Parse(time.RFC3339, secondCommitDate)
	if err != nil {
		t.Fatalf("time.Parse(%q) error = %v", secondCommitDate, err)
	}
	if !newest.AuthoredAt.Equal(want) {
		t.Fatalf("AuthoredAt = %v, want %v", newest.AuthoredAt, want)
	}
	if len(newest.SHA) != 40 || !strings.HasPrefix(newest.SHA, newest.ShortSHA) || len(newest.ShortSHA) < 7 {
		t.Fatalf("SHA = %q ShortSHA = %q", newest.SHA, newest.ShortSHA)
	}
	if newest.SHA != revOf(t, dir, "HEAD") {
		t.Fatalf("newest SHA = %q, want HEAD", newest.SHA)
	}
}

func TestCommitsKeepsTheUnitSeparatorInAuthorAndSubject(t *testing.T) {
	dir := branchWithTwoCommits(t)
	commitOn(t, dir, "d.txt", "fix\x1fthe\x1fparser", "Grace\x1fHopper <grace@example.invalid>", firstCommitDate)

	list, err := Commits(t.Context(), dir, "main")
	if err != nil {
		t.Fatalf("Commits() error = %v, want the separator kept in the fields", err)
	}
	if len(list.Commits) != 3 {
		t.Fatalf("commits = %d, want all 3", len(list.Commits))
	}
	if newest := list.Commits[0]; newest.Subject != "fix\x1fthe\x1fparser" || newest.Author != "Grace\x1fHopper" {
		t.Fatalf("newest = %+v, want the subject and author unchanged", newest)
	}
}

func TestCommitsCutAnOverlongSubjectInsteadOfFailingTheList(t *testing.T) {
	dir := branchWithTwoCommits(t)
	commitOn(t, dir, "d.txt", strings.Repeat("x", 5000), "Ada Lovelace <ada@example.invalid>", thirdCommitDate)

	list, err := Commits(t.Context(), dir, "main")
	if err != nil {
		t.Fatalf("Commits() error = %v, want the list to survive an overlong subject", err)
	}
	if len(list.Commits) != 3 || list.Total != 3 {
		t.Fatalf("Total = %d commits = %d, want all 3 listed", list.Total, len(list.Commits))
	}
	if subject := list.Commits[0].Subject; len(subject) >= 5000 || !strings.HasSuffix(subject, "..") {
		t.Fatalf("subject = %d bytes, want it cut and ending with \"..\"", len(subject))
	}
}

func TestCommitsCapsAtFiveHundredAndKeepsTheNewest(t *testing.T) {
	dir := newRepo(t)
	addLinearCommits(t, dir, 501)

	list, err := Commits(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 501 || !list.Truncated || len(list.Commits) != 500 {
		t.Fatalf("Total = %d Truncated = %v commits = %d, want 501 true 500", list.Total, list.Truncated, len(list.Commits))
	}
	if newest := list.Commits[0].Subject; newest != "commit 501" {
		t.Fatalf("newest = %q, want the last commit", newest)
	}
	if oldest := list.Commits[499].Subject; oldest != "commit 2" {
		t.Fatalf("oldest listed = %q, want the second commit", oldest)
	}
}

func addLinearCommits(t *testing.T, dir string, count int) {
	t.Helper()
	var stream strings.Builder
	tip := revOf(t, dir, "HEAD")
	for idx := 1; idx <= count; idx++ {
		message := fmt.Sprintf("commit %d", idx)
		parent := ""
		if idx == 1 {
			parent = "from " + tip + "\n"
		}
		fmt.Fprintf(&stream, "commit refs/heads/session/x\nauthor Ada Lovelace <ada@example.invalid> %d +0000\ncommitter Ada Lovelace <ada@example.invalid> %d +0000\ndata %d\n%s\n%s\n", 1798761600+idx, 1798761600+idx, len(message), message, parent)
	}
	runGitStdin(t, dir, stream.String(), "fast-import", "--quiet")
}

func TestCommitsOfABranchWithNoNewCommitIsEmptyNotNull(t *testing.T) {
	dir := newRepo(t)

	list, err := Commits(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 0 || list.Truncated || list.Commits == nil || len(list.Commits) != 0 {
		t.Fatalf("list = %+v, want no commit and an empty (not null) list", list)
	}
}

func TestCommitsCapsTheListAndSaysSo(t *testing.T) {
	dir := branchWithTwoCommits(t)
	ctx := t.Context()

	capped, err := commitsUpTo(ctx, dir, "main", 1)
	if err != nil {
		t.Fatal(err)
	}
	if capped.Total != 2 || !capped.Truncated || len(capped.Commits) != 1 || capped.Commits[0].Subject != "second change" {
		t.Fatalf("capped = %+v, want total 2, truncated, the newest commit only", capped)
	}

	whole, err := commitsUpTo(ctx, dir, "main", 2)
	if err != nil {
		t.Fatal(err)
	}
	if whole.Truncated || len(whole.Commits) != 2 {
		t.Fatalf("whole = %+v, want both commits and not truncated", whole)
	}
}

func TestCommitsRefusesABaseThatLooksLikeAFlag(t *testing.T) {
	dir := branchWithTwoCommits(t)

	_, err := Commits(t.Context(), dir, "--output=nowhere")
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("err = %v, want ErrLooksLikeFlag", err)
	}
}

func TestCommitsWithoutAnyBaseBranchIsRefused(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "trunk")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "only")

	_, err := Commits(t.Context(), dir, "")
	if !errors.Is(err, ErrNoBase) {
		t.Fatalf("err = %v, want ErrNoBase", err)
	}
}
