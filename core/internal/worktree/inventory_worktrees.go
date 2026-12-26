package worktree

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errSessionsRead = localized.NewSentinel(clitext.WorktreeSessionsRead, "worktree: cannot read the sessions directory")

const listParallelism = 8

// Condition is what a look at a worktree folder found.
type Condition int

// Conditions of a worktree.
const (
	// Readable is a worktree git can read.
	Readable Condition = iota
	// Missing is a worktree whose folder is gone.
	Missing
	// Broken is a folder that git does not read as a worktree of its own.
	Broken
)

// Comparison measures a branch against the default branch of its repository.
type Comparison struct {
	Base   string
	Ahead  int
	Behind int
	Merged bool
}

// Worktree is a worktree of a session, or one left in the sessions folder with none, whose Session is then empty. Only
// its first four fields are set unless it is [Readable].
type Worktree struct {
	Path       string
	Repository string
	Session    string
	Condition  Condition

	Branch   string
	Head     string
	Dirty    bool
	Usage    Usage
	Unpushed *int
	// FreeSince is the time of the last commit of a worktree no session occupies, nil for the others.
	FreeSince *int64
	// StaleBase reports a repository whose default branch no longer exists, which leaves Comparison nil.
	StaleBase bool
	// Comparison is nil when the repository has no default branch to compare with.
	Comparison *Comparison
}

type place struct {
	path       string
	repository string
	session    string
}

func (p place) in(condition Condition) Worktree {
	return Worktree{Path: p.path, Repository: p.repository, Session: p.session, Condition: condition}
}

// Worktrees returns the worktrees of the sessions of this machine and the ones no session occupies any more in the
// repositories of the workspace, sorted by path.
func (i *Inventory) Worktrees(ctx context.Context) ([]Worktree, error) {
	places, err := i.places()
	if err != nil {
		return nil, err
	}
	return i.describe(ctx, places, NewEntryBudget(TotalUsageEntries))
}

func (i *Inventory) places() ([]place, error) {
	places, occupied, repositories := i.occupiedPlaces()
	for repository := range repositories {
		free, err := i.freePlaces(repository, occupied)
		if err != nil {
			return nil, err
		}
		places = append(places, free...)
	}
	for _, repository := range i.projectFolders() {
		if repositories[repository] {
			continue
		}
		free, err := i.freePlaces(repository, occupied)
		if err != nil {
			i.log.Warn("worktree list: a project repository cannot be scanned, skipped", "path", repository, "err", err)
			continue
		}
		places = append(places, free...)
	}
	return places, nil
}

func (i *Inventory) occupiedPlaces() ([]place, map[string]bool, map[string]bool) {
	var places []place
	occupied := make(map[string]bool)
	repositories := make(map[string]bool)
	for _, occupant := range i.workspaces.Occupants() {
		if occupant.Host != "" {
			continue
		}
		if occupant.Path != "" {
			path := filepath.Clean(occupant.Path)
			repository := repositoryOfSessionPath(path)
			occupied[resolvedPath(path)] = true
			repositories[repository] = true
			places = append(places, place{path: path, repository: repository, session: occupant.Session})
		}
		if occupant.Repository == "" {
			continue
		}
		if folder, ok := i.workspaces.Folder(occupant.Repository); ok {
			repositories[folder] = true
		}
	}
	return places, occupied, repositories
}

func (i *Inventory) projectFolders() []string {
	var folders []string
	for _, project := range i.workspaces.Projects() {
		for _, name := range append([]string{project.Name}, project.Repositories...) {
			if folder, ok := i.workspaces.Folder(name); ok {
				folders = append(folders, folder)
			}
		}
	}
	return folders
}

func repositoryOfSessionPath(path string) string {
	return filepath.Dir(filepath.Dir(filepath.Dir(path)))
}

func (i *Inventory) freePlaces(repository string, occupied map[string]bool) ([]place, error) {
	root := i.checkouts.sessionsRoot(repository)
	dirents, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSessionsRead, err)
	}
	var free []place
	for _, dirent := range dirents {
		path := filepath.Join(root, dirent.Name())
		if !dirent.IsDir() || occupied[resolvedPath(path)] {
			continue
		}
		free = append(free, place{path: path, repository: repository})
	}
	return free, nil
}

type described struct {
	worktree Worktree
	listed   bool
	err      error
}

func (i *Inventory) describe(ctx context.Context, places []place, budget *EntryBudget) ([]Worktree, error) {
	bases := newBaseResolver()
	results := make([]described, len(places))
	slots := make(chan struct{}, listParallelism)
	var group sync.WaitGroup
	for index, spot := range places {
		group.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			found, listed, err := i.look(ctx, bases, budget, spot)
			results[index] = described{worktree: found, listed: listed, err: err}
		})
	}
	group.Wait()
	worktrees := make([]Worktree, 0, len(places))
	for index := range results {
		if results[index].err != nil {
			return nil, results[index].err
		}
		if results[index].listed {
			worktrees = append(worktrees, results[index].worktree)
		}
	}
	slices.SortFunc(worktrees, func(a, b Worktree) int { return strings.Compare(a.Path, b.Path) })
	return worktrees, nil
}

func (i *Inventory) look(ctx context.Context, bases *baseResolver, budget *EntryBudget, spot place) (Worktree, bool, error) {
	_, err := os.Stat(spot.path)
	if errors.Is(err, fs.ErrNotExist) {
		return spot.in(Missing), true, nil
	}
	if err != nil {
		i.log.Warn("worktree list: a worktree cannot be inspected, listed as broken", "path", spot.path, "err", err)
		return spot.in(Broken), true, nil
	}
	own, err := isOwnToplevel(ctx, spot.path)
	if err != nil {
		return Worktree{}, false, err
	}
	if !own {
		return spot.in(Broken), spot.session != "", nil
	}
	found, err := i.read(ctx, bases, budget, spot)
	if err == nil {
		return found, true, nil
	}
	if ctx.Err() != nil {
		return Worktree{}, false, ctx.Err()
	}
	i.log.Warn("worktree list: a worktree cannot be read, listed as broken", "path", spot.path, "err", err)
	return spot.in(Broken), true, nil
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

func (i *Inventory) read(ctx context.Context, bases *baseResolver, budget *EntryBudget, spot place) (Worktree, error) {
	found := spot.in(Readable)
	branch, err := sessiondiff.Branch(ctx, spot.path)
	if err != nil {
		return found, err
	}
	head, err := sessiondiff.Head(ctx, spot.path)
	if err != nil {
		return found, err
	}
	clean, err := i.checkouts.IsCleanAt(ctx, spot.path)
	if err != nil {
		return found, err
	}
	usage, err := DiskUsage(ctx, spot.path, DefaultUsageEntries, budget)
	if err != nil {
		return found, err
	}
	found.Branch, found.Head, found.Dirty, found.Usage = branch, head, !clean, usage
	if branch != "" {
		unpushed, unpushedErr := sessiondiff.Unpushed(ctx, spot.path)
		if unpushedErr != nil {
			return found, unpushedErr
		}
		found.Unpushed = &unpushed
	}
	if spot.session == "" {
		freeSince, timeErr := sessiondiff.HeadTime(ctx, spot.path)
		if timeErr != nil {
			return found, timeErr
		}
		found.FreeSince = &freeSince
	}
	err = found.compare(ctx, bases)
	return found, err
}

func (w *Worktree) compare(ctx context.Context, bases *baseResolver) error {
	base, err := bases.resolve(ctx, w.Repository, w.Path)
	if errors.Is(err, sessiondiff.ErrStaleBase) {
		w.StaleBase = true
		return nil
	}
	if errors.Is(err, sessiondiff.ErrNoBase) {
		return nil
	}
	if err != nil {
		return err
	}
	merged, err := sessiondiff.Merged(ctx, w.Path, base)
	if err != nil {
		return err
	}
	ahead, behind, err := sessiondiff.Distance(ctx, w.Path, base)
	if err != nil {
		return err
	}
	w.Comparison = &Comparison{Base: base, Ahead: ahead, Behind: behind, Merged: merged}
	return nil
}

type baseResolver struct {
	mu           sync.Mutex
	repositories map[string]*resolvedBase
}

type resolvedBase struct {
	once sync.Once
	name string
	err  error
}

func newBaseResolver() *baseResolver {
	return &baseResolver{repositories: make(map[string]*resolvedBase)}
}

func (r *baseResolver) resolve(ctx context.Context, repository, path string) (string, error) {
	r.mu.Lock()
	slot, ok := r.repositories[repository]
	if !ok {
		slot = &resolvedBase{}
		r.repositories[repository] = slot
	}
	r.mu.Unlock()
	slot.once.Do(func() { slot.name, slot.err = sessiondiff.ResolveBase(ctx, path) })
	return slot.name, slot.err
}
