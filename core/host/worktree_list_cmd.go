package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type worktreeEntry struct {
	Path    string  `json:"path"`
	Repo    string  `json:"repo"`
	Session *string `json:"session"`
	Missing bool    `json:"missing"`
	Broken  bool    `json:"broken"`
	Branch  string  `json:"branch"`
	Base    string  `json:"base"`
	Head    string  `json:"head"`
	Dirty   bool    `json:"dirty"`
	Merged  *bool   `json:"merged"`

	BaseStale bool `json:"baseStale"`

	Ahead        *int   `json:"ahead"`
	Behind       *int   `json:"behind"`
	Size         *int64 `json:"size"`
	SizeComplete *bool  `json:"sizeComplete"`
	FreeSince    *int64 `json:"freeSince"`
}

type worktreeListView struct {
	Worktrees []worktreeEntry `json:"worktrees"`
}

type worktreeCandidate struct {
	path    string
	repo    string
	session *string
}

func worktreeListLeaf(name contracts.Name, store *state.State, worktrees *worktree.Worktreer, instanceID string, log *slog.Logger) contracts.LeafNode {
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		candidates, err := worktreeCandidates(store, instanceID, log)
		if err != nil {
			return contracts.Result{}, err
		}
		entries, err := describeWorktrees(ctx, worktrees, candidates, worktree.NewEntryBudget(worktree.TotalUsageEntries), log)
		if err != nil {
			return contracts.Result{}, err
		}
		b, err := json.Marshal(worktreeListView{Worktrees: entries})
		return contracts.DataResult(string(b)), err
	}).Reach(contracts.UIReachAll())
}

func worktreeCandidates(store *state.State, instanceID string, log *slog.Logger) ([]worktreeCandidate, error) {
	candidates, linked, repos := sessionWorktrees(store)
	for repo := range repos {
		orphans, err := orphanWorktrees(repo, instanceID, linked)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, orphans...)
	}
	for _, repo := range projectRepoPaths(store) {
		if repos[repo] {
			continue
		}
		orphans, err := orphanWorktrees(repo, instanceID, linked)
		if err != nil {
			log.Warn("worktree list: a project repository cannot be scanned, skipped", "path", repo, "err", err)
			continue
		}
		candidates = append(candidates, orphans...)
	}
	return candidates, nil
}

func sessionWorktrees(store *state.State) ([]worktreeCandidate, map[string]bool, map[string]bool) {
	var candidates []worktreeCandidate
	linked := make(map[string]bool)
	repos := make(map[string]bool)
	workspace := store.WorkspaceRoot()
	sessions := store.SnapshotSessions()
	for idx := range sessions {
		sess := &sessions[idx]
		if sess.Host != "" {
			continue
		}
		if sess.Worktree != "" {
			path := filepath.Clean(sess.Worktree)
			repo := repoOfSessionWorktree(path)
			name := sess.Name
			linked[path] = true
			repos[repo] = true
			candidates = append(candidates, worktreeCandidate{path: path, repo: repo, session: &name})
		}
		if workspace != "" && sess.RepoName() != "" {
			repos[manager.RepoFor(workspace, sess.RepoName())] = true
		}
	}
	return candidates, linked, repos
}

func projectRepoPaths(store *state.State) []string {
	workspace := store.WorkspaceRoot()
	if workspace == "" {
		return nil
	}
	var paths []string
	projects := store.SnapshotProjects()
	for index := range projects {
		project := &projects[index]
		paths = append(paths, manager.RepoFor(workspace, project.Name))
		for _, repo := range project.Repos {
			paths = append(paths, manager.RepoFor(workspace, repo))
		}
	}
	return paths
}

func repoOfSessionWorktree(path string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(path)))
}

func orphanWorktrees(repo, instanceID string, linked map[string]bool) ([]worktreeCandidate, error) {
	root := worktree.SessionsRoot(repo, instanceID)
	dirents, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errWorktreeSessionsRead, err)
	}
	var orphans []worktreeCandidate
	for _, dirent := range dirents {
		path := filepath.Join(root, dirent.Name())
		if !dirent.IsDir() || linked[path] {
			continue
		}
		orphans = append(orphans, worktreeCandidate{path: path, repo: repo})
	}
	return orphans, nil
}

const worktreeListParallelism = 8

type describedWorktree struct {
	entry  worktreeEntry
	listed bool
	err    error
}

func describeWorktrees(ctx context.Context, worktrees *worktree.Worktreer, candidates []worktreeCandidate, budget *worktree.EntryBudget, log *slog.Logger) ([]worktreeEntry, error) {
	bases := newBaseResolver()
	results := make([]describedWorktree, len(candidates))
	slots := make(chan struct{}, worktreeListParallelism)
	var group sync.WaitGroup
	for index, candidate := range candidates {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			entry, listed, err := describeWorktree(ctx, worktrees, bases, budget, candidate, log)
			results[index] = describedWorktree{entry: entry, listed: listed, err: err}
		})
	}
	group.Wait()
	entries := make([]worktreeEntry, 0, len(candidates))
	for index := range results {
		if results[index].err != nil {
			return nil, results[index].err
		}
		if results[index].listed {
			entries = append(entries, results[index].entry)
		}
	}
	slices.SortFunc(entries, func(a, b worktreeEntry) int { return strings.Compare(a.Path, b.Path) })
	return entries, nil
}

type baseResolver struct {
	mu    sync.Mutex
	repos map[string]*resolvedBase
}

type resolvedBase struct {
	once sync.Once
	name string
	err  error
}

func newBaseResolver() *baseResolver {
	return &baseResolver{repos: make(map[string]*resolvedBase)}
}

func (r *baseResolver) resolve(ctx context.Context, repo, path string) (string, error) {
	r.mu.Lock()
	slot, ok := r.repos[repo]
	if !ok {
		slot = &resolvedBase{}
		r.repos[repo] = slot
	}
	r.mu.Unlock()
	slot.once.Do(func() { slot.name, slot.err = sessiondiff.ResolveBase(ctx, path) })
	return slot.name, slot.err
}

func describeWorktree(ctx context.Context, worktrees *worktree.Worktreer, bases *baseResolver, budget *worktree.EntryBudget, candidate worktreeCandidate, log *slog.Logger) (worktreeEntry, bool, error) {
	_, err := os.Stat(candidate.path)
	if errors.Is(err, fs.ErrNotExist) {
		return worktreeEntry{Path: candidate.path, Repo: candidate.repo, Session: candidate.session, Missing: true}, true, nil
	}
	if err != nil {
		log.Warn("worktree list: a worktree cannot be inspected, listed as broken", "path", candidate.path, "err", err)
		return brokenEntry(candidate), true, nil
	}
	own, err := isOwnToplevel(ctx, candidate.path)
	if err != nil {
		return worktreeEntry{}, false, err
	}
	if !own {
		if candidate.session == nil {
			return worktreeEntry{}, false, nil
		}
		return brokenEntry(candidate), true, nil
	}
	entry, err := fillWorktree(ctx, worktrees, bases, budget, candidate)
	if err == nil {
		return entry, true, nil
	}
	if ctx.Err() != nil {
		return worktreeEntry{}, false, ctx.Err()
	}
	log.Warn("worktree list: a worktree cannot be read, listed as broken", "path", candidate.path, "err", err)
	return brokenEntry(candidate), true, nil
}

func isOwnToplevel(ctx context.Context, path string) (bool, error) {
	top, err := sessiondiff.Toplevel(ctx, path)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, nil
	}
	resolved, resolveErr := filepath.EvalSymlinks(path)
	return resolveErr == nil && filepath.Clean(top) == filepath.Clean(resolved), nil
}

func brokenEntry(candidate worktreeCandidate) worktreeEntry {
	return worktreeEntry{Path: candidate.path, Repo: candidate.repo, Session: candidate.session, Broken: true}
}

func fillWorktree(ctx context.Context, worktrees *worktree.Worktreer, bases *baseResolver, budget *worktree.EntryBudget, candidate worktreeCandidate) (worktreeEntry, error) {
	entry := worktreeEntry{Path: candidate.path, Repo: candidate.repo, Session: candidate.session}
	branch, err := sessiondiff.Branch(ctx, candidate.path)
	if err != nil {
		return entry, err
	}
	head, err := sessiondiff.Head(ctx, candidate.path)
	if err != nil {
		return entry, err
	}
	clean, err := worktrees.IsCleanAt(ctx, candidate.path)
	if err != nil {
		return entry, err
	}
	entry.Branch, entry.Head, entry.Dirty = branch, head, !clean
	usage, err := worktree.DiskUsage(ctx, candidate.path, worktree.DefaultUsageEntries, budget)
	if err != nil {
		return entry, err
	}
	entry.Size, entry.SizeComplete = &usage.Bytes, &usage.Complete
	if candidate.session == nil {
		var freeSince int64
		freeSince, err = sessiondiff.HeadTime(ctx, candidate.path)
		if err != nil {
			return entry, err
		}
		entry.FreeSince = &freeSince
	}
	base, err := bases.resolve(ctx, candidate.repo, candidate.path)
	if errors.Is(err, sessiondiff.ErrStaleBase) {
		entry.BaseStale = true
		return entry, nil
	}
	if errors.Is(err, sessiondiff.ErrNoBase) {
		return entry, nil
	}
	if err != nil {
		return entry, err
	}
	merged, err := sessiondiff.Merged(ctx, candidate.path, base)
	if err != nil {
		return entry, err
	}
	ahead, behind, err := sessiondiff.Distance(ctx, candidate.path, base)
	if err != nil {
		return entry, err
	}
	entry.Base, entry.Merged = base, &merged
	entry.Ahead, entry.Behind = &ahead, &behind
	return entry, nil
}
