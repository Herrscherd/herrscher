package host

import (
	"errors"
	"io/fs"
	"syscall"
)

func socketAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}
