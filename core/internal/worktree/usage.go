package worktree

import (
	"context"
	"io/fs"
	"path/filepath"
	"sync/atomic"
)

// DefaultUsageEntries bounds how many entries one disk usage walk visits before it stops and reports an incomplete size.
const DefaultUsageEntries = 50000

// TotalUsageEntries bounds how many entries all the disk usage walks of one listing visit together.
const TotalUsageEntries = 200000

// Usage is the size of the regular files under a directory and whether the walk saw all of them.
type Usage struct {
	Bytes    int64
	Complete bool
}

// EntryBudget is a count of entries shared by the disk usage walks that hold it, safe for concurrent walks.
type EntryBudget struct {
	left atomic.Int64
}

// NewEntryBudget returns a budget of n entries.
func NewEntryBudget(size int64) *EntryBudget {
	budget := &EntryBudget{}
	budget.left.Store(size)
	return budget
}

func (b *EntryBudget) take() bool {
	return b.left.Add(-1) >= 0
}

// DiskUsage sums the sizes of the regular files under root, without following symbolic links. It stops after maxEntries entries of its own or once budget is spent, and then reports an incomplete size; it stops with the context's error when ctx is done.
func DiskUsage(ctx context.Context, root string, maxEntries int, budget *EntryBudget) (Usage, error) {
	walk := &usageWalk{root: root, maxEntries: maxEntries, budget: budget, usage: Usage{Complete: true}}
	err := filepath.WalkDir(root, func(path string, dirent fs.DirEntry, err error) error {
		return walk.visit(ctx, path, dirent, err)
	})
	return walk.usage, err
}

type usageWalk struct {
	root       string
	maxEntries int
	budget     *EntryBudget
	visited    int
	usage      Usage
}

func (walk *usageWalk) visit(ctx context.Context, path string, dirent fs.DirEntry, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		return walk.unreadable(path, err)
	}
	if !walk.admit() {
		walk.usage.Complete = false
		return fs.SkipAll
	}
	if dirent.Type().IsRegular() {
		walk.addSize(dirent)
	}
	return nil
}

func (walk *usageWalk) unreadable(path string, err error) error {
	if path == walk.root {
		return err
	}
	walk.usage.Complete = false
	return nil
}

func (walk *usageWalk) admit() bool {
	walk.visited++
	return walk.visited <= walk.maxEntries && walk.budget.take()
}

func (walk *usageWalk) addSize(dirent fs.DirEntry) {
	info, err := dirent.Info()
	if err != nil {
		walk.usage.Complete = false
		return
	}
	walk.usage.Bytes += info.Size()
}
