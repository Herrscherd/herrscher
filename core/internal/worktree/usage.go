package worktree

import (
	"context"
	"errors"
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
func NewEntryBudget(n int64) *EntryBudget {
	budget := &EntryBudget{}
	budget.left.Store(n)
	return budget
}

func (b *EntryBudget) take() bool {
	return b.left.Add(-1) >= 0
}

// DiskUsage sums the sizes of the regular files under root, without following symbolic links. It stops after maxEntries entries of its own or once budget is spent, and then reports an incomplete size; it stops with the context's error when ctx is done.
func DiskUsage(ctx context.Context, root string, maxEntries int, budget *EntryBudget) (Usage, error) {
	usage := Usage{Complete: true}
	visited := 0
	err := filepath.WalkDir(root, func(path string, dirent fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if path == root {
				return err
			}
			usage.Complete = false
			return nil
		}
		visited++
		if visited > maxEntries || !budget.take() {
			usage.Complete = false
			return fs.SkipAll
		}
		if !dirent.Type().IsRegular() {
			return nil
		}
		info, err := dirent.Info()
		if err != nil {
			usage.Complete = false
			return nil
		}
		usage.Bytes += info.Size()
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return usage, err
	}
	return usage, nil
}
