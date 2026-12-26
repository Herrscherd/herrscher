package sessiongit

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	parentDirName = ".."
	gitDirName    = ".git"
)

func revertPath(raw string) (string, error) {
	if raw == "" || filepath.IsAbs(raw) || slices.Contains(strings.Split(filepath.ToSlash(raw), "/"), parentDirName) {
		return "", ErrRevertPath
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(raw)))
	if clean == "." {
		return "", ErrRevertPath
	}
	if err := localname.Check(filepath.FromSlash(clean)); err != nil {
		return "", failure(ErrRevertPath, err)
	}
	if slices.ContainsFunc(strings.Split(clean, "/"), isGitDirName) {
		return "", ErrRevertGitDir
	}
	return clean, nil
}

func isGitDirName(part string) bool {
	return strings.EqualFold(part, gitDirName)
}

func refuseLinkedPath(dir, clean string) error {
	current := dir
	var info fs.FileInfo
	for part := range strings.SplitSeq(clean, "/") {
		current = filepath.Join(current, part)
		var err error
		info, err = os.Lstat(current)
		if err != nil {
			return failure(ErrRevertAbsent, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return ErrRevertSymlink
		}
	}
	if !info.Mode().IsRegular() {
		return ErrRevertAbsent
	}
	return nil
}
