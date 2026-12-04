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
	temp, err := h.writeTemp(dir, content)
	if err != nil {
		return err
	}
	if err := h.root.Chmod(temp, mode); err != nil {
		return errors.Join(err, h.root.Remove(temp))
	}
	if err := h.root.Rename(temp, rel); err != nil {
		return errors.Join(err, h.root.Remove(temp))
	}
	return nil
}

func (h homeFS) writeTemp(dir string, content []byte) (string, error) {
	suffix, err := randomSuffix()
	if err != nil {
		return "", err
	}
	name := filepath.Join(dir, "."+suffix+".tmp")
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

const tempNameBytes = 8

func randomSuffix() (string, error) {
	raw := make([]byte, tempNameBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("draw a temporary name: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
