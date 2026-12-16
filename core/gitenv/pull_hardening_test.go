package gitenv_test

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestPullDoesNotRunThePostMergeHookOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	controlOrigin, control := originAndClone(t)
	controlMarker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, control, "config", "core.hooksPath", hooksWithHook(t, "post-merge", controlMarker))
	advanceOrigin(t, controlOrigin, "two")
	requireRawFires(t, control, controlMarker, "pull", "--ff-only")

	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "core.hooksPath", hooksWithHook(t, "post-merge", marker))
	advanceOrigin(t, origin, "two")
	requireCompleted(t, clone, marker, "pull", "--ff-only")
	if got, want := gitenvtest.Git(t, clone, "rev-parse", "HEAD"), gitenvtest.Git(t, origin, "rev-parse", "HEAD"); got != want {
		t.Fatalf("pull under gitenv left HEAD at %s, want %s from the remote", got, want)
	}
}
