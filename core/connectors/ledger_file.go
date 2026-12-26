package connectors

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

type ledgerFile[T any] struct {
	path      string
	unread    error
	unwritten error
}

func (f ledgerFile[T]) load() (T, error) {
	var content, none T
	raw, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	if err != nil {
		return none, fmt.Errorf("%w: %w", f.unread, err)
	}
	if err := json.Unmarshal(raw, &content); err != nil {
		return none, fmt.Errorf("%w: %w", f.unread, err)
	}
	return content, nil
}

func (f ledgerFile[T]) save(content T) error {
	raw, err := json.Marshal(content)
	if err != nil {
		return fmt.Errorf("%w: %w", f.unwritten, err)
	}
	if err := os.MkdirAll(filepath.Dir(f.path), dirMode); err != nil {
		return fmt.Errorf("%w: %w", f.unwritten, err)
	}
	if err := atomicfile.Write(f.path, raw, fileMode); err != nil {
		return fmt.Errorf("%w: %w", f.unwritten, err)
	}
	return nil
}
