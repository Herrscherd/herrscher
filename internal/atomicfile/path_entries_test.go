package atomicfile

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/internal/localname"
)

func TestPathEntriesRefuseALastElementThatIsNotLocal(t *testing.T) {
	path := t.TempDir() + string(filepath.Separator) + ".."
	unchanged := func(current []byte) ([]byte, error) { return current, nil }
	operations := map[string]func() error{
		"Stage": func() error {
			staged, err := Stage(path, []byte("x"), 0o600)
			if err == nil {
				err = staged.Abort()
			}
			return err
		},
		"Write": func() error {
			return Write(path, []byte("x"), 0o600)
		},
		"WriteStream": func() error {
			return WriteStream(path, strings.NewReader("x"), 0o600)
		},
		"Update": func() error {
			return Update(t.Context(), path, 0o600, unchanged)
		},
	}
	for operation, run := range operations {
		if err := run(); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("%s(%q) = %v, want localname.ErrNotLocal", operation, path, err)
		}
	}
}
