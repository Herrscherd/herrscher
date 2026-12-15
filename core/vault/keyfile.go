package vault

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
)

func readKey(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrKeyAbsent)
	}
	if err != nil {
		return nil, fmt.Errorf("stat vault key: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("vault key: %w", ErrKeyNotRegular)
	}
	file, err := openKeyFile(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrKeyAbsent)
	}
	if err != nil {
		return nil, fmt.Errorf("open vault key: %w", err)
	}
	defer closeKeyFile(file)
	info, err = file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat vault key: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("vault key: %w", ErrKeyNotRegular)
	}
	if keyFileOpen(info) {
		return nil, ErrKeyFileOpen
	}
	data, err := io.ReadAll(io.LimitReader(file, keyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read vault key: %w", err)
	}
	if len(data) != keyBytes {
		return nil, ErrKeyLength
	}
	return data, nil
}

func closeKeyFile(file *os.File) {
	if err := file.Close(); err != nil {
		slog.Warn("close vault key file", "err", err)
	}
}
