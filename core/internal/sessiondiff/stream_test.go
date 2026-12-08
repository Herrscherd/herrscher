package sessiondiff

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGitRawReadsSessionRepositoryNotInheritedGitDir(t *testing.T) {
	session := newRepo(t)
	other := newRepo(t)
	writeFile(t, filepath.Join(other, "b.txt"), "other\n")
	runGit(t, other, "add", "-A")
	runGit(t, other, "commit", "-q", "-m", "other")
	want := strings.TrimSpace(runGit(t, session, "rev-parse", "HEAD"))
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))

	got, err := gitRaw(t.Context(), session, nil, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(got) != want {
		t.Fatalf("HEAD = %s, want the session repository's %s", strings.TrimSpace(got), want)
	}
}
