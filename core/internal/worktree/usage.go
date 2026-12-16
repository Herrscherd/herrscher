package worktree

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// DefaultUsageEntries bounds how many entries a disk usage walk visits before it stops and reports an incomplete size.
const DefaultUsageEntries = 50000

// Usage is the size of the regular files under a directory and whether the walk saw all of them.
type Usage struct {
	Bytes    int64
	Complete bool
}

// DiskUsage sums the sizes of the regular files under root, without following symbolic links, and stops after maxEntries entries.
func DiskUsage(root string, maxEntries int) (Usage, error) {
	usage := Usage{Complete: true}
	visited := 0
	err := filepath.WalkDir(root, func(path string, dirent fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			usage.Complete = false
			return nil
		}
		visited++
		if visited > maxEntries {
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
