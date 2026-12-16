package sessiondiff

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/gitref"
)

const (
	firstCommitDate  = "2026-12-01T10:00:00+01:00"
	secondCommitDate = "2026-12-02T09:30:00+01:00"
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

func TestCommitsLeavesUncommittedChangesOut(t *testing.T) {
	dir := branchWithTwoCommits(t)
	writeFile(t, filepath.Join(dir, "unstaged.txt"), "not committed\n")

	list, err := Commits(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 {
		t.Fatalf("Total = %d, want the 2 commits only", list.Total)
	}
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
