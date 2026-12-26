package sessionmove

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
)

const porcelainPathStart = 3

// Uncommitted counts the files a worktree holds outside its last commit, and their size.
type Uncommitted struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// ReadUncommitted reads the state of the worktree at dir without taking its index lock.
func ReadUncommitted(ctx context.Context, dir string) (Uncommitted, error) {
	cmd := gitCommand(ctx, dir, nil, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Uncommitted{}, gitError([]string{"status"}, &stderr, err)
	}
	var total Uncommitted
	entries := strings.Split(stdout.String(), "\x00")
	for index := 0; index < len(entries); index++ {
		entry := entries[index]
		if len(entry) <= porcelainPathStart {
			continue
		}
		status, path := entry[:2], entry[porcelainPathStart:]
		if isRenameOrCopy(status[0]) || isRenameOrCopy(status[1]) {
			index++
		}
		total.Files++
		total.Bytes += fileBytes(filepath.Join(dir, path))
	}
	return total, nil
}

func isRenameOrCopy(column byte) bool {
	return column == 'R' || column == 'C'
}

func fileBytes(path string) int64 {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	return info.Size()
}
