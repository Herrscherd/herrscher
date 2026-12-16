package host

import (
	"fmt"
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

type sessionPathErrors struct {
	outside error
	gitDir  error
	symlink error
	absent  error
}

func relativeSessionPath(raw string, errs sessionPathErrors) (string, error) {
	if raw == "" || filepath.IsAbs(raw) || slices.Contains(strings.Split(filepath.ToSlash(raw), "/"), parentDirName) {
		return "", errs.outside
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(raw)))
	if clean == "." {
		return "", errs.outside
	}
	if err := localname.Check(filepath.FromSlash(clean)); err != nil {
		return "", fmt.Errorf("%w: %w", errs.outside, err)
	}
	if slices.ContainsFunc(strings.Split(clean, "/"), isGitDirName) {
		return "", errs.gitDir
	}
	return clean, nil
}

func isGitDirName(part string) bool {
	return strings.EqualFold(part, gitDirName)
}

func refuseLinkedSessionPath(dir, clean string, errs sessionPathErrors) error {
	current := dir
	var info fs.FileInfo
	for part := range strings.SplitSeq(clean, "/") {
		current = filepath.Join(current, part)
		var err error
		info, err = os.Lstat(current)
		if err != nil {
			return fmt.Errorf("%w: %w", errs.absent, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errs.symlink
		}
	}
	if !info.Mode().IsRegular() {
		return errs.absent
	}
	return nil
}
