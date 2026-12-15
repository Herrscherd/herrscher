package gitenv

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAGitFileWithinTheBoundIsRead(t *testing.T) {
	gitDir, _, err := ownLocations(writeMarker(t, "gitdir: /elsewhere\n"), nil)
	if err != nil {
		t.Fatalf("err = %v, want the gitdir read", err)
	}
	if gitDir != "/elsewhere" {
		t.Fatalf("gitDir = %q, want /elsewhere", gitDir)
	}
}

func TestAGitFileLargerThanTheBoundIsRefusedInsteadOfRead(t *testing.T) {
	_, _, err := ownLocations(writeMarker(t, "gitdir: /elsewhere\n"+strings.Repeat("#", maxGitFileSize)), nil)
	var refusal WorktreeRedirectError
	if !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want WorktreeRedirectError", err)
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
