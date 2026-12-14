package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	herrscherDir = ".herrscher"
	scratchDir   = herrscherDir + "/tmp"
)

// WriteFileAt writes content to rel under root through a temporary file renamed over it, so a link already at rel is replaced or refused, never written through.
func WriteFileAt(root *os.Root, rel string, content []byte, mode fs.FileMode) error {
	return homeFS{root: root}.write(rel, content, mode)
}

type homeFS struct {
	root *os.Root
}

func openHome(home string) (homeFS, error) {
	if err := os.MkdirAll(home, dirMode); err != nil {
		return homeFS{}, fmt.Errorf("create %s: %w", home, err)
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return homeFS{}, fmt.Errorf("open %s: %w", home, err)
	}
	return homeFS{root: root}, nil
}

func (h homeFS) close() error {
	return h.root.Close()
}

func withHome(dir string, use func(homeFS) error) error {
	opened, err := openHome(dir)
	if err != nil {
		return err
	}
	return errors.Join(use(opened), opened.close())
}

func (h homeFS) symlinkedComponent(rel string) (string, bool, error) {
	current := ""
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		current = filepath.Join(current, part)
		info, err := h.root.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("inspect %s: %w", current, err)
		}
		if info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return current, true, nil
		}
	}
	return "", false, nil
}

func (h homeFS) refuseSymlinkedPath(rel string) error {
	link, found, err := h.symlinkedComponent(rel)
	if err != nil {
		return err
	}
	if found {
		return &SymlinkedFileError{Path: filepath.Join(h.root.Name(), link)}
	}
	return nil
}

func (h homeFS) read(rel string) ([]byte, error) {
	if err := h.refuseSymlinkedPath(rel); err != nil {
		return nil, err
	}
	return h.root.ReadFile(rel)
}

func (h homeFS) write(rel string, content []byte, mode fs.FileMode) error {
	if err := h.refuseSymlinkedPath(rel); err != nil {
		return err
	}
	dir := filepath.Dir(rel)
	if err := h.root.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	parent, err := h.root.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	atomicfile.SweepLogged(filepath.Join(h.root.Name(), rel))
	return errors.Join(renameFailure(rel, atomicfile.WriteIn(parent, filepath.Base(rel), content, mode), lockedByOpenFile), parent.Close())
}

func (h homeFS) remove(rel string) error {
	err := h.root.Remove(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// FileInUseError reports a provider file another program holds open, so its replacement is refused.
type FileInUseError struct {
	Path string
}

func (e *FileInUseError) Error() string {
	return e.Path + " is open in another program, close the provider that holds it and start the session again"
}

func renameFailure(rel string, err error, locked func(error) bool) error {
	if locked(err) {
		return &FileInUseError{Path: rel}
	}
	return err
}
