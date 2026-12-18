package host

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func socketAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

func socketMissing(path string) bool {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	_, err = root.Lstat(filepath.Base(path))
	return errors.Is(errors.Join(err, root.Close()), fs.ErrNotExist)
}

func dialAbsent(err error, path string) bool {
	return socketAbsent(err) || socketMissing(path)
}
