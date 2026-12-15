package gitenv

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAGitFileWithinTheBoundIsRead(t *testing.T) {
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	gitDir, _, err := ownLocations(writeMarker(t, "gitdir: "+elsewhere+"\n"), nil)
	if err != nil {
		t.Fatalf("err = %v, want the gitdir read", err)
	}
	if gitDir != elsewhere {
		t.Fatalf("gitDir = %q, want %q", gitDir, elsewhere)
	}
}

func TestAGitFileLargerThanTheBoundIsRefusedInsteadOfRead(t *testing.T) {
	_, _, err := ownLocations(writeMarker(t, "gitdir: /elsewhere\n"+strings.Repeat("#", maxGitFileSize)), nil)
	if _, refused := errors.AsType[WorktreeRedirectError](err); !refused {
		t.Fatalf("err = %v, want WorktreeRedirectError", err)
	}
}

func TestAGitSymlinkToAFileOutsideTheWorktreeIsRefused(t *testing.T) {
	top := t.TempDir()
	outside := filepath.Join(t.TempDir(), "gitfile")
	if err := os.WriteFile(outside, []byte("gitdir: "+filepath.Join(t.TempDir(), "gitdir")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(top, gitMarker)); err != nil {
		t.Fatal(err)
	}

	_, _, err := ownLocations(top, nil)
	if _, unreadable := errors.AsType[SettingsError](err); !unreadable {
		t.Fatalf("err = %v, want SettingsError for a .git symlink leaving the worktree", err)
	}
}

func writeMarker(t *testing.T, content string) string {
	t.Helper()
	top := t.TempDir()
	if err := os.WriteFile(filepath.Join(top, gitMarker), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return top
}
