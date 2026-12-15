package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/stagingtest"
)

func TestWriteFileAtSweepsAStaleStagingFileOfTheTarget(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "rin"), dirMode); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	stale := filepath.Join(dir, "rin", ".auth.json.4242570")
	fresh := filepath.Join(dir, "rin", ".auth.json.4242571")
	stagingtest.Plant(t, stale, time.Hour)
	stagingtest.Plant(t, fresh, time.Second)

	if err := WriteFileAt(root, "rin/auth.json", []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFileAt: %v", err)
	}

	stagingtest.Absent(t, stale)
	stagingtest.Present(t, fresh)
}
