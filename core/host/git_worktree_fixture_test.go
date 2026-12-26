package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const frameFile = "frame.go"

func gitIn(ctx context.Context, t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := gitenv.Command(ctx, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}
}

func writeFrame(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, frameFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFrame(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, frameFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
