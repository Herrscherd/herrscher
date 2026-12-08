package checkpoint

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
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
	cmd := gitenv.Command(t.Context(), args...)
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
	changes, err := store.Changes(ctx, dir, first.Commit, second.Commit)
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

func TestChangesOfAKnownIntervalAreAnsweredWithoutGit(t *testing.T) {
	var store Store
	dir := initRepo(t)
	ctx := context.Background()
	first, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t1", Text: "premier"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "tui/frame.go", "package tui\nvar x = 1\n")
	second, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t2", Text: "second"})
	if err != nil {
		t.Fatal(err)
	}
	listed, err := store.Changes(ctx, dir, first.Commit, second.Commit)
	if err != nil || len(listed) != 1 {
		t.Fatalf("first listing = %+v, %v", listed, err)
	}

	t.Setenv("PATH", t.TempDir())
	again, err := store.Changes(ctx, dir, first.Commit, second.Commit)
	if err != nil {
		t.Fatalf("a listed interval asked git again: %v", err)
	}
	if len(again) != 1 || again[0] != listed[0] {
		t.Fatalf("cached changes = %+v, want %+v", again, listed)
	}
	if _, err := store.Changes(ctx, dir, second.Commit, first.Commit); err == nil {
		t.Fatal("an unknown interval answered without git")
	}
}

func TestChangesCacheEvictsTheLeastRecentlyUsedPair(t *testing.T) {
	store := &Store{}
	keyOf := func(index int) changesKey {
		return changesKey{dir: "d", from: strconv.Itoa(index), to: "t"}
	}
	for index := range changesCacheLimit {
		store.rememberChanges(keyOf(index), []Change{{Path: "f", Added: 1}})
	}
	if _, ok := store.cachedChanges(keyOf(0)); !ok {
		t.Fatal("the oldest pair is missing before any eviction")
	}
	store.rememberChanges(keyOf(changesCacheLimit), []Change{{Path: "g", Added: 1}})
	if _, ok := store.cachedChanges(keyOf(0)); !ok {
		t.Fatal("the pair used most recently was evicted")
	}
	if _, ok := store.cachedChanges(keyOf(1)); ok {
		t.Fatal("the least recently used pair was kept")
	}
}

func TestChangesCacheStaysWithinItsLimit(t *testing.T) {
	var store Store
	for index := range 3 * changesCacheLimit {
		store.rememberChanges(changesKey{dir: "d", from: strconv.Itoa(index), to: "t"}, []Change{{Path: "f", Added: 1}})
	}
	if n := len(store.changes); n > changesCacheLimit {
		t.Fatalf("cache holds %d intervals, want at most %d", n, changesCacheLimit)
	}
}

func TestChangesCacheKeepsPairsTouchedBeforeAFullInsertion(t *testing.T) {
	store := &Store{}
	keyOf := func(index int) changesKey {
		return changesKey{dir: "d", from: strconv.Itoa(index), to: "t"}
	}
	for index := range changesCacheLimit {
		store.rememberChanges(keyOf(index), []Change{{Path: "f", Added: 1}})
	}
	if _, ok := store.cachedChanges(keyOf(0)); !ok {
		t.Fatal("the oldest pair is missing before any eviction")
	}
	store.rememberChanges(keyOf(1), []Change{{Path: "h", Added: 2}})
	store.rememberChanges(keyOf(changesCacheLimit), []Change{{Path: "g", Added: 1}})
	if _, ok := store.cachedChanges(keyOf(0)); !ok {
		t.Fatal("the pair read most recently was evicted")
	}
	if _, ok := store.cachedChanges(keyOf(1)); !ok {
		t.Fatal("the pair stored again most recently was evicted")
	}
	if _, ok := store.cachedChanges(keyOf(2)); ok {
		t.Fatal("the least recently used pair was kept")
	}
}

func TestChangesCacheIsSafeForConcurrentUse(t *testing.T) {
	store := &Store{}
	keyOf := func(index int) changesKey {
		return changesKey{dir: "d", from: strconv.Itoa(index), to: "t"}
	}
	const workers, rounds = 8, 2000
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Go(func() {
			for round := range rounds {
				key := keyOf(worker*rounds + round)
				store.rememberChanges(key, []Change{{Path: "f", Added: 1}})
				store.cachedChanges(key)
			}
		})
	}
	wg.Wait()
	if n := len(store.changes); n > changesCacheLimit || n != store.changesOrder.Len() {
		t.Fatalf("cache holds %d intervals over a list of %d, want at most %d and one list entry each", n, store.changesOrder.Len(), changesCacheLimit)
	}
}

func TestCachedChangesCannotBeAlteredThroughACallersResult(t *testing.T) {
	var store Store
	dir := initRepo(t)
	ctx := context.Background()
	first, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t1", Text: "premier"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "tui/frame.go", "package tui\nvar x = 1\n")
	second, err := store.Take(ctx, dir, "alpha", Meta{Turn: "t2", Text: "second"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Changes(ctx, dir, first.Commit, second.Commit); err != nil {
		t.Fatal(err)
	}
	cached, err := store.Changes(ctx, dir, first.Commit, second.Commit)
	if err != nil || len(cached) != 1 {
		t.Fatalf("cached listing = %+v, %v", cached, err)
	}
	want := cached[0]
	cached[0].Path = "altered by the caller"
	again, err := store.Changes(ctx, dir, first.Commit, second.Commit)
	if err != nil || len(again) != 1 || again[0] != want {
		t.Fatalf("listing after a caller altered its result = %+v, %v, want %+v", again, err, want)
	}
}
