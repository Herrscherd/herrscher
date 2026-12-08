package rtk

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestExecuteGitReadsTheTargetRepoDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	parasite := gitenvtest.NewRepo(t, "main")
	gitenvtest.PointInheritedGitDirAt(t, parasite)
	t.Chdir(target)
	var out bytes.Buffer
	code, err := execute(t.Context(), []string{"git", "rev-parse", "--absolute-git-dir"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("exit code %d: %s", code, out.String())
	}
	if got := strings.TrimSpace(out.String()); got != filepath.Join(target, ".git") {
		t.Fatalf("git read %q, want the target repository", got)
	}
}
