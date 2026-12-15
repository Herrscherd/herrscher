// Package checkpoint keeps the history of a session's worktree as git commits,
// one per user message, so the worktree can be rewound to any of them and the
// rewind undone. It owns that git plumbing and nothing else: the caller decides
// when a checkpoint is taken, which worktree it belongs to, and the key its refs
// are filed under.
package checkpoint

import (
	"bytes"
	"cmp"
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	checkpointRefRoot   = "refs/herrscher/checkpoints/"
	undoRefRoot         = "refs/herrscher/undo/"
	turnTrailer         = "Herrscher-Turn"
	conversationTrailer = "Herrscher-Conversation"
	entryFormat         = "%(refname)%00%(objectname)%00%(creatordate:unix)%00%(contents:subject)%00%(trailers:key=" + turnTrailer + ",valueonly,separator=%x20)%00%(trailers:key=" + conversationTrailer + ",valueonly,separator=%x20)"
	identityName        = "herrscher"
	identityMail        = "checkpoint@herrscher.invalid"
	restorePointSubject = "herrscher: état avant retour en arrière"
	emptyTurnSubject    = "(message vide)"
	entryFieldCount     = 6
	numstatFieldCount   = 3
	nameStatusStride    = 2
	binaryCount         = "-"
	deletedStatus       = "D"
	indexFileName       = "index"
	tempDirPattern      = "herrscher-checkpoint-"
	changesCacheLimit   = 1024
)

var (
	// ErrNoCheckpoint is returned when a key has no checkpoint with the asked number.
	ErrNoCheckpoint = errors.New("no checkpoint")
	// ErrNoUndo is returned when there is no rewind to undo.
	ErrNoUndo = errors.New("nothing to undo")
	// ErrBadKey is returned for a key that cannot name a git ref.
	ErrBadKey = errors.New("invalid checkpoint key")
	// ErrOutsideWorktree is returned when a checkpoint would touch a path outside its worktree.
	ErrOutsideWorktree = errors.New("path outside worktree")
)

// Store serializes the git operations of each worktree, so two checkpoints under one key never share a number.
type Store struct {
	mu           sync.Mutex
	dirs         map[string]*sync.Mutex
	changesMu    sync.Mutex
	changes      map[changesKey]*list.Element
	changesOrder list.List
}

type changesKey struct {
	dir  string
	from string
	to   string
}

type changeEntry struct {
	key     changesKey
	changes []Change
}

// Meta describes the user message a checkpoint is taken before.
type Meta struct {
	Turn         string
	Text         string
	Conversation string
}

// Entry is one checkpoint under a key, as listed by [Store.List].
type Entry struct {
	Index        int
	Commit       string
	Turn         string
	Text         string
	Conversation string
	At           time.Time
}

// Change is one file a checkpoint interval touched, with its line counts.
type Change struct {
	Path    string
	Added   int
	Removed int
}

// Take records the current state of dir as the next checkpoint under key. It
// returns an error wrapping [ErrBadKey] for a key that cannot name a ref.
func (s *Store) Take(ctx context.Context, dir, key string, meta Meta) (Entry, error) {
	if err := validKey(key); err != nil {
		return Entry{}, err
	}
	unlock := s.lockDir(dir)
	defer unlock()
	entries, err := listLocked(ctx, dir, key)
	if err != nil {
		return Entry{}, err
	}
	index := nextIndex(entries)
	commit, err := snapshotLocked(ctx, dir, commitMessage(meta))
	if err != nil {
		return Entry{}, err
	}
	_, err = git(ctx, dir, nil, nil, "update-ref", checkpointRef(key, index), commit)
	if err != nil {
		return Entry{}, err
	}
	return Entry{Index: index, Commit: commit, Turn: meta.Turn, Text: meta.Text, Conversation: meta.Conversation, At: time.Now().UTC()}, nil
}

// List returns the checkpoints under key, oldest first. It returns no entries
// when the key has none.
func (s *Store) List(ctx context.Context, dir, key string) ([]Entry, error) {
	if err := validKey(key); err != nil {
		return nil, err
	}
	unlock := s.lockDir(dir)
	defer unlock()
	return listLocked(ctx, dir, key)
}

// Get returns checkpoint number index under key. It returns an error wrapping
// [ErrNoCheckpoint] when there is none with that number.
func (s *Store) Get(ctx context.Context, dir, key string, index int) (Entry, error) {
	entries, err := s.List(ctx, dir, key)
	if err != nil {
		return Entry{}, err
	}
	for _, entry := range entries {
		if entry.Index == index {
			return entry, nil
		}
	}
	return Entry{}, fmt.Errorf("%w: %s #%d", ErrNoCheckpoint, key, index)
}

// Current returns the tree of dir as it is now, without recording it.
func (s *Store) Current(ctx context.Context, dir string) (string, error) {
	unlock := s.lockDir(dir)
	defer unlock()
	return snapshotTree(ctx, dir)
}

// Changes lists the files that differ between two commits, from a bounded cache.
func (s *Store) Changes(ctx context.Context, dir, before, after string) ([]Change, error) {
	key := changesKey{dir: dir, from: before, to: after}
	if changes, ok := s.cachedChanges(key); ok {
		return changes, nil
	}
	out, err := git(ctx, dir, nil, nil, "diff-tree", "-r", "-z", "--numstat", "--no-renames", before, after)
	if err != nil {
		return nil, err
	}
	changes := parseNumstat(out)
	s.rememberChanges(key, changes)
	return slices.Clone(changes), nil
}

func (s *Store) cachedChanges(key changesKey) ([]Change, bool) {
	s.changesMu.Lock()
	defer s.changesMu.Unlock()
	element, ok := s.changes[key]
	if !ok {
		return nil, false
	}
	s.changesOrder.MoveToFront(element)
	entry, ok := element.Value.(changeEntry)
	if !ok {
		return nil, false
	}
	return slices.Clone(entry.changes), true
}

func (s *Store) rememberChanges(key changesKey, changes []Change) {
	s.changesMu.Lock()
	defer s.changesMu.Unlock()
	if s.changes == nil {
		s.changes = make(map[changesKey]*list.Element)
	}
	if element, known := s.changes[key]; known {
		element.Value = changeEntry{key: key, changes: changes}
		s.changesOrder.MoveToFront(element)
		return
	}
	if len(s.changes) >= changesCacheLimit {
		s.evictLeastRecentChanges()
	}
	s.changes[key] = s.changesOrder.PushFront(changeEntry{key: key, changes: changes})
}

func (s *Store) evictLeastRecentChanges() {
	oldest := s.changesOrder.Back()
	if oldest == nil {
		return
	}
	entry, ok := oldest.Value.(changeEntry)
	if ok {
		delete(s.changes, entry.key)
	}
	s.changesOrder.Remove(oldest)
}

// Restore rewinds the worktree dir to checkpoint index under key. It first
// records the state it replaces, so [Store.Undo] can bring it back. It returns
// the checkpoint restored.
func (s *Store) Restore(ctx context.Context, dir, key string, index int) (Entry, error) {
	target, err := s.Get(ctx, dir, key, index)
	if err != nil {
		return Entry{}, err
	}
	unlock := s.lockDir(dir)
	defer unlock()
	if err := restoreLocked(ctx, dir, undoRef(key), target.Commit); err != nil {
		return Entry{}, err
	}
	return target, nil
}

// Undo brings back the state that the last [Store.Restore] under key replaced.
// It returns an error wrapping [ErrNoUndo] when no restore is pending.
func (s *Store) Undo(ctx context.Context, dir, key string) error {
	if err := validKey(key); err != nil {
		return err
	}
	unlock := s.lockDir(dir)
	defer unlock()
	ref := undoRef(key)
	previous, err := resolveRef(ctx, dir, ref)
	if err != nil {
		return err
	}
	if previous == "" {
		return fmt.Errorf("%w: %s", ErrNoUndo, key)
	}
	return restoreLocked(ctx, dir, ref, previous)
}

// HasUndo reports whether [Store.Undo] would find a restore to undo.
func (s *Store) HasUndo(ctx context.Context, dir, key string) bool {
	if validKey(key) != nil {
		return false
	}
	unlock := s.lockDir(dir)
	defer unlock()
	ref, err := resolveRef(ctx, dir, undoRef(key))
	return err == nil && ref != ""
}

// Materialize applies commit to the worktree of dir, replacing its files the
// same way [Store.Restore] does, without recording a checkpoint for it.
func (s *Store) Materialize(ctx context.Context, dir, commit string) error {
	unlock := s.lockDir(dir)
	defer unlock()
	fromTree, err := snapshotTree(ctx, dir)
	if err != nil {
		return err
	}
	toTree, err := treeOf(ctx, dir, commit)
	if err != nil {
		return err
	}
	return applyTree(ctx, dir, fromTree, toTree)
}

// Head returns the commit that HEAD of dir points to.
func Head(ctx context.Context, dir string) (string, error) {
	out, err := git(ctx, dir, nil, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func restoreLocked(ctx context.Context, dir, undoRef, target string) error {
	current, err := snapshotLocked(ctx, dir, restorePointSubject)
	if err != nil {
		return err
	}
	if _, err = git(ctx, dir, nil, nil, "update-ref", undoRef, current); err != nil {
		return err
	}
	currentTree, err := treeOf(ctx, dir, current)
	if err != nil {
		return err
	}
	targetTree, err := treeOf(ctx, dir, target)
	if err != nil {
		return err
	}
	return applyTree(ctx, dir, currentTree, targetTree)
}

func applyTree(ctx context.Context, dir, fromTree, toTree string) error {
	raw, err := git(ctx, dir, nil, nil, "diff-tree", "-r", "-z", "--name-status", "--no-renames", fromTree, toTree)
	if err != nil {
		return err
	}
	var written []string
	for _, change := range parseNameStatus(raw) {
		if change.status != deletedStatus {
			written = append(written, change.path)
			continue
		}
		if err := removeInside(dir, change.path); err != nil {
			return err
		}
	}
	if len(written) == 0 {
		return nil
	}
	return withTempIndex(func(index string) error {
		env := indexEnv(index)
		if _, err := git(ctx, dir, env, nil, "read-tree", toTree); err != nil {
			return err
		}
		stdin := bytes.Join(pathsWithNul(written), nil)
		_, err := git(ctx, dir, env, bytes.NewReader(stdin), "checkout-index", "-f", "-z", "--stdin")
		return err
	})
}

func snapshotLocked(ctx context.Context, dir, message string) (string, error) {
	tree, err := snapshotTree(ctx, dir)
	if err != nil {
		return "", err
	}
	return commitTree(ctx, dir, tree, message)
}

func snapshotTree(ctx context.Context, dir string) (string, error) {
	var tree string
	err := withTempIndex(func(index string) error {
		env := indexEnv(index)
		if _, err := git(ctx, dir, env, nil, "add", "-A"); err != nil {
			return err
		}
		out, err := git(ctx, dir, env, nil, "write-tree")
		if err != nil {
			return err
		}
		tree = strings.TrimSpace(string(out))
		return nil
	})
	return tree, err
}

func commitTree(ctx context.Context, dir, tree, message string) (string, error) {
	env := []string{
		"GIT_AUTHOR_NAME=" + identityName, "GIT_AUTHOR_EMAIL=" + identityMail,
		"GIT_COMMITTER_NAME=" + identityName, "GIT_COMMITTER_EMAIL=" + identityMail,
	}
	out, err := git(ctx, dir, env, nil, "commit-tree", tree, "-m", message)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func treeOf(ctx context.Context, dir, commit string) (string, error) {
	out, err := git(ctx, dir, nil, nil, "rev-parse", commit+"^{tree}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func listLocked(ctx context.Context, dir, key string) ([]Entry, error) {
	prefix := checkpointPrefix(key)
	out, err := git(ctx, dir, nil, nil, "for-each-ref", "--format="+entryFormat, prefix)
	if err != nil {
		return nil, err
	}
	entries := parseEntries(out, prefix)
	slices.SortFunc(entries, func(a, b Entry) int { return cmp.Compare(a.Index, b.Index) })
	return entries, nil
}

func resolveRef(ctx context.Context, dir, ref string) (string, error) {
	out, err := git(ctx, dir, nil, nil, "for-each-ref", "--format=%(objectname)", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func checkpointRef(key string, index int) string {
	return checkpointPrefix(key) + strconv.Itoa(index)
}

func checkpointPrefix(key string) string {
	return checkpointRefRoot + key + "/"
}

func undoRef(key string) string {
	return undoRefRoot + key
}

func nextIndex(entries []Entry) int {
	if len(entries) == 0 {
		return 1
	}
	return entries[len(entries)-1].Index + 1
}

func indexEnv(index string) []string {
	return []string{"GIT_INDEX_FILE=" + index}
}

func git(ctx context.Context, dir string, env []string, stdin io.Reader, args ...string) ([]byte, error) {
	cmd := gitenv.CommandIn(ctx, dir, args...)
	gitenv.Extend(cmd, env)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %s: %w", args[0], strings.TrimSpace(stderr.String()), err)
	}
	return stdout.Bytes(), nil
}

func withTempIndex(run func(index string) error) error {
	dir, err := os.MkdirTemp("", tempDirPattern)
	if err != nil {
		return err
	}
	return errors.Join(run(filepath.Join(dir, indexFileName)), os.RemoveAll(dir))
}

func worktreeKey(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(dir)
}

func (s *Store) lockDir(dir string) func() {
	key := worktreeKey(dir)
	s.mu.Lock()
	if s.dirs == nil {
		s.dirs = make(map[string]*sync.Mutex)
	}
	lock, ok := s.dirs[key]
	if !ok {
		lock = new(sync.Mutex)
		s.dirs[key] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

func removeInside(dir, rel string) error {
	if err := localname.Check(rel); err != nil {
		return fmt.Errorf("%w: %w", ErrOutsideWorktree, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	removeErr := root.Remove(rel)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	return errors.Join(removeErr, root.Close())
}

func validKey(key string) error {
	if key == "" || strings.ContainsAny(key, "/\x00") || key == "." || key == ".." {
		return fmt.Errorf("%w: %q", ErrBadKey, key)
	}
	return nil
}

func commitMessage(meta Meta) string {
	subject := strings.Join(strings.Fields(meta.Text), " ")
	if subject == "" {
		subject = emptyTurnSubject
	}
	return subject + "\n\n" + turnTrailer + ": " + meta.Turn + "\n" + conversationTrailer + ": " + meta.Conversation + "\n"
}

func parseEntries(out []byte, prefix string) []Entry {
	var entries []Entry
	for _, record := range strings.Split(string(out), "\n") {
		fields := strings.Split(record, "\x00")
		if len(fields) < entryFieldCount {
			continue
		}
		index, err := strconv.Atoi(strings.TrimPrefix(fields[0], prefix))
		if err != nil {
			continue
		}
		unix, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			continue
		}
		entries = append(entries, Entry{
			Index:        index,
			Commit:       fields[1],
			Text:         fields[3],
			Turn:         strings.TrimSpace(fields[4]),
			Conversation: strings.TrimSpace(fields[5]),
			At:           time.Unix(unix, 0).UTC(),
		})
	}
	return entries
}

type statusChange struct {
	status string
	path   string
}

func parseNameStatus(raw []byte) []statusChange {
	fields := strings.Split(string(raw), "\x00")
	var changes []statusChange
	for offset := 0; offset+1 < len(fields); offset += nameStatusStride {
		status := fields[offset]
		if status == "" {
			continue
		}
		changes = append(changes, statusChange{status: status[:1], path: fields[offset+1]})
	}
	return changes
}

func parseNumstat(raw []byte) []Change {
	fields := strings.Split(string(raw), "\x00")
	var changes []Change
	for _, field := range fields {
		parts := strings.SplitN(field, "\t", numstatFieldCount)
		if len(parts) != numstatFieldCount {
			continue
		}
		added, addedOK := parseCount(parts[0])
		removed, removedOK := parseCount(parts[1])
		if !addedOK || !removedOK {
			continue
		}
		changes = append(changes, Change{Path: parts[2], Added: added, Removed: removed})
	}
	return changes
}

func parseCount(text string) (int, bool) {
	if text == binaryCount {
		return 0, true
	}
	count, err := strconv.Atoi(text)
	return count, err == nil
}

func pathsWithNul(paths []string) [][]byte {
	out := make([][]byte, 0, len(paths))
	for _, path := range paths {
		out = append(out, []byte(path+"\x00"))
	}
	return out
}
