package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestEnsureGitExcludesWritesToTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	other := gitenvtest.NewRepo(t, "other")
	gitenvtest.PointInheritedGitDirAt(t, other)

	if err := EnsureGitExcludes(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	targetExclude := readExclude(t, target)
	for _, pattern := range materializedGitExcludes() {
		if !strings.Contains(targetExclude, pattern) {
			t.Errorf("target exclude lacks %q", pattern)
		}
	}
	if otherExclude := readExclude(t, other); strings.Contains(otherExclude, materializedGitExcludes()[0]) {
		t.Errorf("other repo exclude was written: %q", otherExclude)
	}
}

func readExclude(t *testing.T, repo string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
