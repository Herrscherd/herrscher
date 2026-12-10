package identity

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestFromDirReadsTheTargetRepoConfigDespiteInheritedGitDir(t *testing.T) {
	target := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, target, "config", "user.name", "Target Dev")
	other := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, other, "config", "user.name", "Other Dev")
	gitenvtest.PointInheritedGitDirAt(t, other)

	if got := FromDir(context.Background(), target, "").Name; got != "Target Dev" {
		t.Fatalf("Name = %q, want %q", got, "Target Dev")
	}
}
