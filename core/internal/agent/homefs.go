package agent

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	herrscherDir  = ".herrscher"
	scratchDir    = herrscherDir + "/tmp"
	tempExt       = ".tmp"
	tempNameBytes = 8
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
	temp, err := h.writeTemp(content)
	if err != nil {
		return err
	}
	if err := h.root.Chmod(temp, mode); err != nil {
		return errors.Join(err, h.root.Remove(temp))
	}
	if err := h.root.Rename(temp, rel); err != nil {
		return errors.Join(renameFailure(rel, err, lockedByOpenFile), h.root.Remove(temp))
	}
	return nil
}

func (h homeFS) remove(rel string) error {
	err := h.root.Remove(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (h homeFS) writeTemp(content []byte) (string, error) {
	if err := h.prepareScratch(); err != nil {
		return "", err
	}
	suffix, err := randomSuffix()
	if err != nil {
		return "", err
	}
	name := filepath.Join(scratchDir, suffix+tempExt)
	file, err := h.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, ownerFileMode)
	if err != nil {
		return "", fmt.Errorf("create %s: %w", filepath.Base(name), err)
	}
	_, writeErr := file.Write(content)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", errors.Join(fmt.Errorf("write %s: %w", filepath.Base(name), err), h.root.Remove(name))
	}
	return name, nil
}

func (h homeFS) prepareScratch() error {
	if err := h.refuseSymlinkedPath(scratchDir); err != nil {
		return err
	}
	if err := h.root.MkdirAll(scratchDir, dirMode); err != nil {
		return fmt.Errorf("create %s: %w", scratchDir, err)
	}
	return nil
}

func (h homeFS) sweepScratch() error {
	if err := h.refuseSymlinkedPath(scratchDir); err != nil {
		return err
	}
	entries, err := fs.ReadDir(h.root.FS(), scratchDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list %s: %w", scratchDir, err)
	}
	var errs []error
	for _, entry := range entries {
		errs = append(errs, h.remove(filepath.Join(scratchDir, entry.Name())))
	}
	return errors.Join(errs...)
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

func randomSuffix() (string, error) {
	raw := make([]byte, tempNameBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("draw a temporary name: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
