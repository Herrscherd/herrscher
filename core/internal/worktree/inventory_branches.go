package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// Branch is a local branch, whether a worktree has it checked out, and the session working on it, empty when none does.
type Branch struct {
	Local      sessiondiff.LocalBranch
	CheckedOut bool
	Session    string
}

// Branches is what a repository holds: the branch it is on, its default branch, empty when it has none, the branches
// its worktrees have checked out, and its local and remote branches, each listing cut short when marked truncated.
type Branches struct {
	Current         string
	Default         string
	CheckedOut      []string
	Local           []Branch
	LocalTruncated  bool
	Remote          []sessiondiff.LocalBranch
	RemoteTruncated bool
	FetchedAt       time.Time
}

// Branches returns the branches of the repository target names.
func (i *Inventory) Branches(ctx context.Context, target Target) (Branches, error) {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return Branches{}, err
	}
	current, err := sessiondiff.Branch(ctx, dir)
	if err != nil {
		return Branches{}, err
	}
	base, err := sessiondiff.ResolveBase(ctx, dir)
	if errors.Is(err, sessiondiff.ErrStaleBase) {
		return Branches{}, refuse(RefusedStaleBase, target.Project)
	}
	if err != nil && !errors.Is(err, sessiondiff.ErrNoBase) {
		return Branches{}, err
	}
	worktrees, err := sessiondiff.Worktrees(ctx, dir)
	if err != nil {
		return Branches{}, err
	}
	local, localTruncated, err := sessiondiff.LocalBranches(ctx, dir, base)
	if err != nil {
		return Branches{}, err
	}
	remote, remoteTruncated, err := sessiondiff.RemoteBranches(ctx, dir, base)
	if err != nil {
		return Branches{}, err
	}
	checkedOut := sessiondiff.CheckedOut(worktrees)
	return Branches{
		Current:         current,
		Default:         base,
		CheckedOut:      checkedOut,
		Local:           i.heldBranches(local, checkedOut, worktrees),
		LocalTruncated:  localTruncated,
		Remote:          remote,
		RemoteTruncated: remoteTruncated,
		FetchedAt:       lastFetch(ctx, dir),
	}, nil
}

func lastFetch(ctx context.Context, dir string) time.Time {
	out, err := gitenv.Command(ctx, "-C", dir, "rev-parse", "--git-common-dir").Output()
	if err != nil {
		return time.Time{}
	}
	gitDir := strings.TrimSpace(string(out))
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(dir, gitDir)
	}
	var last time.Time
	for _, path := range fetchHeadPaths(gitDir) {
		if info, err := os.Stat(path); err == nil && info.ModTime().After(last) {
			last = info.ModTime()
		}
	}
	return last
}

func fetchHeadPaths(gitDir string) []string {
	paths := []string{filepath.Join(gitDir, "FETCH_HEAD")}
	entries, err := os.ReadDir(filepath.Join(gitDir, "worktrees"))
	if err != nil {
		return paths
	}
	for _, entry := range entries {
		paths = append(paths, filepath.Join(gitDir, "worktrees", entry.Name(), "FETCH_HEAD"))
	}
	return paths
}

func (i *Inventory) heldBranches(local []sessiondiff.LocalBranch, checkedOut []string, worktrees []sessiondiff.Worktree) []Branch {
	holders := i.holders(worktrees)
	branches := make([]Branch, 0, len(local))
	for _, branch := range local {
		branches = append(branches, Branch{
			Local:      branch,
			CheckedOut: slices.Contains(checkedOut, branch.Name),
			Session:    holders[branch.Name],
		})
	}
	return branches
}

func (i *Inventory) holders(worktrees []sessiondiff.Worktree) map[string]string {
	branchAt := make(map[string]string, len(worktrees))
	for _, checkout := range worktrees {
		if checkout.Branch != "" {
			branchAt[resolvedPath(checkout.Path)] = checkout.Branch
		}
	}
	holders := make(map[string]string)
	for _, occupant := range i.workspaces.Occupants() {
		if !occupant.holds() {
			continue
		}
		if branch, ok := branchAt[resolvedPath(occupant.Path)]; ok {
			holders[branch] = occupant.Session
		}
	}
	return holders
}

func resolvedPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// Attach checks the local branch of the repository target names out in a worktree no session occupies.
func (i *Inventory) Attach(ctx context.Context, target Target, branch string) (Checkout, error) {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return Checkout{}, err
	}
	if gitref.CheckBranch(branch) != nil {
		return Checkout{}, refuse(RefusedBranchName, branch)
	}
	exists, err := i.checkouts.BranchExistsAt(ctx, dir, branch)
	if err != nil {
		return Checkout{}, err
	}
	if !exists {
		return Checkout{}, refuse(RefusedUnknownBranch, branch)
	}
	return i.checkouts.AttachBranch(ctx, dir, attachedName(branch), branch)
}

func attachedName(branch string) string {
	return strings.ReplaceAll(branch, "/", "-")
}

// DeleteBranch deletes the local branch of the repository target names, only when no worktree has it checked out and
// the default branch already holds its commits.
func (i *Inventory) DeleteBranch(ctx context.Context, target Target, branch string) error {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return err
	}
	if gitref.CheckBranch(branch) != nil {
		return refuse(RefusedBranchName, branch)
	}
	commit, err := deletableCommit(ctx, dir, branch)
	if err != nil {
		return err
	}
	err = sessiondiff.DeleteBranch(ctx, dir, branch, commit)
	if errors.Is(err, sessiondiff.ErrBranchMoved) {
		return refuse(RefusedMoved, branch)
	}
	return err
}

func deletableCommit(ctx context.Context, dir, branch string) (string, error) {
	base, err := resolveBase(ctx, dir, branch)
	if err != nil {
		return "", err
	}
	measured, found, err := sessiondiff.BranchDistance(ctx, dir, base, branch)
	if err != nil {
		return "", err
	}
	if !found {
		return "", refuse(RefusedUnknownBranch, branch)
	}
	checkedOut, err := isCheckedOut(ctx, dir, branch)
	if err != nil {
		return "", err
	}
	if checkedOut {
		return "", refuse(RefusedCheckedOut, branch)
	}
	if !measured.IsMerged() {
		return "", refuse(RefusedNotMerged, branch)
	}
	return measured.Commit, nil
}

func isCheckedOut(ctx context.Context, dir, branch string) (bool, error) {
	checkedOut, err := sessiondiff.CheckedOutBranches(ctx, dir)
	return slices.Contains(checkedOut, branch), err
}
