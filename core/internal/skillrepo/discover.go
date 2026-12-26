package skillrepo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrLinkedSkill is the refusal of a folder that is a symbolic link.
var ErrLinkedSkill = errors.New("a folder that links elsewhere cannot be a skill")

// Locate returns the directory of checkout that folder names, refusing a folder that leaves the checkout or is not a real directory.
func Locate(checkout, folder string) (string, error) {
	if err := CheckPath(folder); err != nil {
		return "", err
	}
	if folder == "" {
		return checkout, nil
	}
	isDir, err := isRealDirIn(checkout, folder)
	if err != nil || !isDir {
		return "", ErrPathRefused
	}
	return filepath.Join(checkout, folder), nil
}

func isRealDirIn(checkout, folder string) (bool, error) {
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return false, err
	}
	info, statErr := root.Lstat(folder)
	closeErr := root.Close()
	if statErr != nil {
		return false, statErr
	}
	if closeErr != nil {
		return false, closeErr
	}
	return info.IsDir(), nil
}

// WithContent calls use with the content of the skill folder dir, read through a root that never follows a link out of it.
func WithContent(dir string, use func(content fs.FS) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	useErr := use(root.FS())
	if closeErr := root.Close(); useErr == nil && closeErr != nil {
		return closeErr
	}
	return useErr
}
