//go:build unix

package sessiongit

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func TestRevertFollowsTheUmaskLikeGit(t *testing.T) {
	work := sessiongittest.Authored(t)
	sessiongittest.WriteFile(t, filepath.Join(work, "run.sh"), "run\n")
	if err := os.Chmod(filepath.Join(work, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	sessiongittest.WriteFile(t, filepath.Join(work, revertTracked), revertCommitted)
	gitenvtest.Git(t, work, "add", "run.sh", revertTracked)
	gitenvtest.Git(t, work, "commit", "-q", "-m", "files")

	cases := []struct {
		name  string
		path  string
		umask int
		want  os.FileMode
	}{
		{"regular file under umask 022", revertTracked, 0o022, 0o644},
		{"regular file under umask 002", revertTracked, 0o002, 0o664},
		{"regular file under umask 077", revertTracked, 0o077, 0o600},
		{"executable under umask 002", "run.sh", 0o002, 0o775},
		{"executable under umask 022", "run.sh", 0o022, 0o755},
		{"executable under umask 077", "run.sh", 0o077, 0o700},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			previous := syscall.Umask(tc.umask)
			t.Cleanup(func() { syscall.Umask(previous) })

			sessiongittest.WriteFile(t, filepath.Join(work, tc.path), "edited\n")
			hash := gitenvtest.Git(t, work, "hash-object", "--", tc.path)
			if _, err := revertWith(t, work, revertSeams{}, tc.path, hash); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(filepath.Join(work, tc.path))
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != tc.want {
				t.Fatalf("mode = %v, want %v", info.Mode().Perm(), tc.want)
			}
		})
	}
}
