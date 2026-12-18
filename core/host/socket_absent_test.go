package host

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSocketMissing(t *testing.T) {
	t.Run("absent path in an existing directory", func(t *testing.T) {
		path := testSocketPath(t, "absent.sock")
		if !socketMissing(path) {
			t.Fatalf("socketMissing(%q) = false, want true for a path that does not exist", path)
		}
	})

	t.Run("absent directory", func(t *testing.T) {
		path := filepath.Join(filepath.Dir(testSocketPath(t, "gone.sock")), "missing", "absent.sock")
		if !socketMissing(path) {
			t.Fatalf("socketMissing(%q) = false, want true when its directory does not exist", path)
		}
	})

	t.Run("dangling symbolic link", func(t *testing.T) {
		path := testSocketPath(t, "dangling.sock")
		if err := os.Symlink("target.sock", path); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		if socketMissing(path) {
			t.Fatalf("socketMissing(%q) = true, want false for a dangling link that is present", path)
		}
	})

	t.Run("present file", func(t *testing.T) {
		path := testSocketPath(t, "present.sock")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if socketMissing(path) {
			t.Fatalf("socketMissing(%q) = true, want false for a file that exists", path)
		}
	})
}

func TestSocketMissingInADirectoryThatCannotBeListed(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced here")
	}
	dir := filepath.Join(filepath.Dir(testSocketPath(t, "x.sock")), "searchonly")
	if err := os.Mkdir(dir, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	path := filepath.Join(dir, "absent.sock")
	if socketMissing(path) {
		t.Fatalf("socketMissing(%q) = true, want false when its directory cannot be opened", path)
	}
}
