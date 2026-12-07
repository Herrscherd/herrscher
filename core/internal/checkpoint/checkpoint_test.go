package checkpoint

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	write(t, dir, "main.go", "package main\n")
	write(t, dir, "tui/frame.go", "package tui\n")
	run(t, dir, "add", "-A")
	run(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	return dir
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}
	return string(out)
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTakeLeavesIndexAndWorktreeAlone(t *testing.T) {
	var store Store
	dir := initRepo(t)
	write(t, dir, "tui/frame.go", "package tui // edited\n")
	write(t, dir, "new.txt", "untracked\n")
	indexBefore := run(t, dir, "ls-files", "-s")
	stagedBefore := run(t, dir, "diff", "--cached", "--name-only")

	if _, err := store.Take(context.Background(), dir, "alpha", Meta{Turn: "t1", Text: "premier message"}); err != nil {
		t.Fatal(err)
	}

	if got := run(t, dir, "ls-files", "-s"); got != indexBefore {
		t.Fatalf("index changed by checkpoint:\nbefore %s\nafter %s", indexBefore, got)
	}
	if got := run(t, dir, "diff", "--cached", "--name-only"); got != stagedBefore {
		t.Fatalf("staged set changed: %q", got)
	}
	if got := read(t, dir, "new.txt"); got != "untracked\n" {
		t.Fatalf("working tree changed: %q", got)
	}
}

func TestListReturnsCheckpointsInOrderWithMessage(t *testing.T) {
	var store Store
	dir := initRepo(t)
	ctx := context.Background()
	write(t, dir, "a.txt", "one\n")
	if _, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t1", Text: "ajoute un fichier"}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.txt", "two\n")
	if _, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t2", Text: "modifie le fichier"}); err != nil {
		t.Fatal(err)
	}
	entries, err := store.List(ctx, dir, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Index != 1 || entries[1].Index != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Text != "ajoute un fichier" || entries[1].Turn != "t2" {
		t.Fatalf("entries lost their message or turn: %+v", entries)
	}
	other, err := store.List(ctx, dir, "beta")
	if err != nil || len(other) != 0 {
		t.Fatalf("other session sees checkpoints: %+v %v", other, err)
	}
}

func TestChangesListsFilesTouchedBetweenCheckpoints(t *testing.T) {
	var store Store
	dir := initRepo(t)
	ctx := context.Background()
	first, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t1", Text: "premier"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "tui/frame.go", "package tui\nvar x = 1\n")
	write(t, dir, "added.go", "package x\n")
	second, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t2", Text: "second"})
	if err != nil {
		t.Fatal(err)
	}
	changes, err := Changes(ctx, dir, first.Commit, second.Commit)
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]Change)
	for _, change := range changes {
		got[change.Path] = change
	}
	if _, ok := got["tui/frame.go"]; !ok || len(got) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	if got["tui/frame.go"].Added != 1 || got["tui/frame.go"].Removed != 0 {
		t.Fatalf("numstat wrong: %+v", got["tui/frame.go"])
	}
}

func TestRestoreRevertsCodeToCheckpointAndUndoBringsBackCurrent(t *testing.T) {
	var store Store
	dir := initRepo(t)
	ctx := context.Background()
	if _, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t1", Text: "avant"}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "tui/frame.go", "package tui // after\n")
	write(t, dir, "created.go", "package x\n")

	if _, err := store.Restore(ctx, dir, "alpha", 1); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "tui/frame.go"); got != "package tui\n" {
		t.Fatalf("frame.go not restored: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "created.go")); !os.IsNotExist(err) {
		t.Fatalf("file created after checkpoint still present: %v", err)
	}
	if !store.HasUndo(ctx, dir, "alpha") {
		t.Fatal("restore did not keep an undo point")
	}

	if err := store.Undo(ctx, dir, "alpha"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "tui/frame.go"); got != "package tui // after\n" {
		t.Fatalf("undo did not bring back the state before restore: %q", got)
	}
	if got := read(t, dir, "created.go"); got != "package x\n" {
		t.Fatalf("undo lost the file created after checkpoint: %q", got)
	}
}

func TestUndoWithoutRestoreFails(t *testing.T) {
	var store Store
	dir := initRepo(t)
	if err := store.Undo(context.Background(), dir, "alpha"); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("undo err = %v", err)
	}
}

func TestRejectsAKeyWithSeparator(t *testing.T) {
	var store Store
	dir := initRepo(t)
	if _, err := store.Take(context.Background(), dir, "a/b", Meta{}); err == nil {
		t.Fatal("key with / accepted")
	}
}

func TestRemoveInsideNeverFollowsASymlinkOutOfTheWorktree(t *testing.T) {
	worktree := t.TempDir()
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victim, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(worktree, "link")); err != nil {
		t.Fatal(err)
	}
	if err := removeInside(worktree, filepath.Join("link", "victim.txt")); err == nil {
		t.Fatal("removing through a symlink that leaves the worktree must fail")
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("the file outside the worktree was deleted: %v", err)
	}
}

func TestRestoreNeverWritesOutsideTheWorktreeThroughASymlinkedDir(t *testing.T) {
	var store Store
	dir := initRepo(t)
	ctx := context.Background()
	if _, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t1", Text: "avant"}); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "tui/frame.go", "package tui // after\n")
	if _, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t2", Text: "après"}); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.RemoveAll(filepath.Join(dir, "tui")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "tui")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Restore(ctx, dir, "alpha", 1); err != nil {
		t.Fatalf("restore over a symlinked directory: %v", err)
	}
	if got := read(t, dir, "tui/frame.go"); got != "package tui\n" {
		t.Fatalf("frame.go not restored inside the worktree: %q", got)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("restore wrote outside the worktree through a symlink: %v", entries)
	}
}

func emptyIndexTree(t *testing.T, dir string) string {
	t.Helper()
	index := filepath.Join(t.TempDir(), "index")
	for _, args := range [][]string{{"add", "-A"}, {"write-tree"}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
		if args[0] == "write-tree" {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

func TestTakeRecordsTheTreeAnEmptyIndexWouldSnapshot(t *testing.T) {
	var store Store
	dir := initRepo(t)
	write(t, dir, ".gitignore", "*.log\n")
	write(t, dir, "secret.log", "tracked before the ignore rule\n")
	run(t, dir, "add", "-f", "secret.log")
	run(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "ignored but tracked")
	write(t, dir, "main.go", "package main // edited\n")
	write(t, dir, "tui/frame.go", "package tui // staged\n")
	run(t, dir, "add", "tui/frame.go")
	write(t, dir, "tui/frame.go", "package tui // edited after staging\n")
	write(t, dir, "secret.log", "tracked and edited\n")
	write(t, dir, "build.log", "ignored untracked\n")
	write(t, dir, "fresh/new.txt", "untracked\n")
	if err := os.Remove(filepath.Join(dir, "tui", "frame.go")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "tui/frame.go", "package tui // recreated\n")
	want := emptyIndexTree(t, dir)

	entry, err := store.Take(t.Context(), dir, "alpha", Meta{Turn: "t1", Text: "message"})
	if err != nil {
		t.Fatal(err)
	}

	if got := run(t, dir, "rev-parse", entry.Commit+"^{tree}"); strings.TrimSpace(got) != want {
		t.Fatalf("checkpoint tree = %s, want the empty-index tree %s", got, want)
	}
}

func TestTakeSnapshotsAWorktreeWithoutAnIndex(t *testing.T) {
	var store Store
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	write(t, dir, "notes.txt", "untracked\n")

	entry, err := store.Take(t.Context(), dir, "alpha", Meta{Turn: "t1", Text: "message"})
	if err != nil {
		t.Fatal(err)
	}

	if got := run(t, dir, "ls-tree", "--name-only", entry.Commit); got != "notes.txt\n" {
		t.Fatalf("checkpoint holds %q, want notes.txt", got)
	}
}

func TestCheckpointOfOneWorktreeDoesNotWaitForAnother(t *testing.T) {
	var store Store
	busy, idle := initRepo(t), initRepo(t)
	release := store.lockDir(busy)
	defer release()
	done := make(chan error, 1)
	go func() {
		_, err := store.Take(t.Context(), idle, "alpha", Meta{Turn: "t1", Text: "message"})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a checkpoint waited for the lock of another worktree")
	}
}

func TestTakeRecordsTheTreeAnEmptyIndexWouldSnapshotForFlaggedEntries(t *testing.T) {
	var store Store
	dir := initRepo(t)
	write(t, dir, "skipped.txt", "committed\n")
	write(t, dir, "assumed.txt", "committed\n")
	run(t, dir, "add", "skipped.txt", "assumed.txt")
	run(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "flagged")
	write(t, dir, "skipped.txt", "edited under skip-worktree\n")
	run(t, dir, "update-index", "--skip-worktree", "skipped.txt")
	write(t, dir, "assumed.txt", "edited under assume-unchanged\n")
	run(t, dir, "update-index", "--assume-unchanged", "assumed.txt")
	want := emptyIndexTree(t, dir)

	entry, err := store.Take(t.Context(), dir, "alpha", Meta{Turn: "t1", Text: "message"})
	if err != nil {
		t.Fatal(err)
	}

	if got := run(t, dir, "rev-parse", entry.Commit+"^{tree}"); strings.TrimSpace(got) != want {
		t.Fatalf("checkpoint tree = %s, want the empty-index tree %s", got, want)
	}
}

func TestSymlinkedWorktreePathWaitsOnTheSameLock(t *testing.T) {
	var store Store
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	unlock := store.lockDir(dir)
	acquired := make(chan struct{})
	go func() {
		store.lockDir(link)()
		close(acquired)
	}()

	select {
	case <-acquired:
		t.Fatal("a symlink to the worktree took a different lock than the worktree")
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	select {
	case <-acquired:
	case <-time.After(5 * time.Second):
		t.Fatal("the symlink never acquired the lock after the worktree released it")
	}
}
