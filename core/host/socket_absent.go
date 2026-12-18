package host

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

func socketAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

func socketMissing(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

func dialAbsent(err error, path string) bool {
	return socketAbsent(err) || socketMissing(path)
}
