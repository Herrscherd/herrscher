package provision

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionConfigWriteDoesNotFollowASymlinkAtItsPath(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatalf("victim: %v", err)
	}
	if err := os.Symlink(victim, filepath.Join(dir, sessionConfigFile)); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	path, err := writeSessionConfig(dir, []byte("config"))
	if err != nil {
		t.Fatalf("writeSessionConfig: %v", err)
	}
	kept, err := os.ReadFile(victim)
	if err != nil || string(kept) != "keep" {
		t.Fatalf("the symlink target was written: %q, %v", kept, err)
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("config path is not a regular file: %v, %v", info, err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v, want 0600", info.Mode().Perm())
	}
	body, err := os.ReadFile(path)
	if err != nil || string(body) != "config" {
		t.Fatalf("config body = %q, %v", body, err)
	}
}
