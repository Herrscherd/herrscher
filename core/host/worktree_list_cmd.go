package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const nsWorktree = "worktree"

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
}

type worktreeListView struct {
	Worktrees []worktreeEntry `json:"worktrees"`
}

type worktreeCandidate struct {
	path    string
	repo    string
	session *string
}

func worktreeListVerb(store *state.State, worktrees *worktree.Worktreer, instanceID string) contracts.Cmd {
	return contracts.New(nsWorktree, "list").Reads().
		Help(clitext.CmdWorktreeListHelp).
		Do(func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			candidates, err := worktreeCandidates(store, instanceID)
			if err != nil {
				return contracts.Result{}, err
			}
			entries, err := describeWorktrees(ctx, worktrees, candidates)
			if err != nil {
				return contracts.Result{}, err
			}
			slices.SortFunc(entries, func(a, b worktreeEntry) int { return strings.Compare(a.Path, b.Path) })
			b, err := json.Marshal(worktreeListView{Worktrees: entries})
			return contracts.DataResult(string(b)), err
		})
}

func worktreeCandidates(store *state.State, instanceID string) ([]worktreeCandidate, error) {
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
		if workspace != "" && sess.Project != "" {
			repos[manager.RepoFor(workspace, sess.Project)] = true
		}
	}
	for repo := range repos {
		orphans, err := orphanWorktrees(repo, instanceID, linked)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, orphans...)
	}
	return candidates, nil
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

func describeWorktrees(ctx context.Context, worktrees *worktree.Worktreer, candidates []worktreeCandidate) ([]worktreeEntry, error) {
	entries := make([]worktreeEntry, 0, len(candidates))
	for _, candidate := range candidates {
		entry, listed, err := describeWorktree(ctx, worktrees, candidate)
		if err != nil {
			return nil, err
		}
		if listed {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func describeWorktree(ctx context.Context, worktrees *worktree.Worktreer, candidate worktreeCandidate) (worktreeEntry, bool, error) {
	_, err := os.Stat(candidate.path)
	if errors.Is(err, fs.ErrNotExist) {
		return worktreeEntry{Path: candidate.path, Repo: candidate.repo, Session: candidate.session, Missing: true}, true, nil
	}
	if err != nil {
		return worktreeEntry{}, false, fmt.Errorf("%w: %w", errWorktreeStat, err)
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
	entry, err := fillWorktree(ctx, worktrees, candidate)
	if err == nil {
		return entry, true, nil
	}
	if ctx.Err() != nil {
		return worktreeEntry{}, false, ctx.Err()
	}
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
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false, nil
	}
	return filepath.Clean(top) == filepath.Clean(resolved), nil
}

func brokenEntry(candidate worktreeCandidate) worktreeEntry {
	return worktreeEntry{Path: candidate.path, Repo: candidate.repo, Session: candidate.session, Broken: true}
}

func fillWorktree(ctx context.Context, worktrees *worktree.Worktreer, candidate worktreeCandidate) (worktreeEntry, error) {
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
	base, err := sessiondiff.ResolveBase(ctx, candidate.path)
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
	entry.Base, entry.Merged = base, &merged
	return entry, nil
}
