package skilllibrary

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"syscall"
)

const (
	errWindowsInvalidName     = syscall.Errno(123)
	errWindowsFilenameTooLong = syscall.Errno(206)
)

type conditionProbe struct {
	dir     string
	root    *os.Root
	openErr error
	open    bool
}

func newConditionProbe(dir string) *conditionProbe {
	return &conditionProbe{dir: dir}
}

func (p *conditionProbe) matches(pattern string) (bool, error) {
	if p.dir == "" {
		return false, nil
	}
	if !p.open {
		p.open = true
		p.root, p.openErr = os.OpenRoot(p.dir)
	}
	if errors.Is(p.openErr, fs.ErrNotExist) {
		return false, nil
	}
	if p.openErr != nil {
		return false, p.openErr
	}
	watched := &readWatch{inner: p.root.FS()}
	matches, err := fs.Glob(watched, pattern)
	if err != nil || len(matches) > 0 {
		return len(matches) > 0, err
	}
	return false, watched.failure
}

func (p *conditionProbe) close() error {
	if p.root == nil {
		return nil
	}
	return p.root.Close()
}

type readWatch struct {
	inner   fs.FS
	failure error
}

func (w *readWatch) Open(name string) (fs.File, error) {
	file, err := w.inner.Open(name)
	w.record(err)
	return file, err
}

func (w *readWatch) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(w.inner, name)
	w.record(err)
	return info, err
}

func (w *readWatch) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(w.inner, name)
	w.record(err)
	return entries, err
}

func (w *readWatch) record(err error) {
	if w.failure == nil && hidesAMatch(err) {
		w.failure = err
	}
}

func hidesAMatch(err error) bool {
	errno, fromSystem := errors.AsType[syscall.Errno](err)
	return fromSystem && !errors.Is(err, fs.ErrNotExist) && !namesNothing(errno)
}

func namesNothing(errno syscall.Errno) bool {
	return namesNothingOn(runtime.GOOS, errno)
}

func namesNothingOn(goos string, errno syscall.Errno) bool {
	if goos == "windows" && (errno == errWindowsInvalidName || errno == errWindowsFilenameTooLong) {
		return true
	}
	return errno == syscall.ENOTDIR || errno == syscall.ELOOP || errno == syscall.ENAMETOOLONG
}
