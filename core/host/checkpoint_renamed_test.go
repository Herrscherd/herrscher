package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
)

func TestARenamedSessionListsAndRewindsTheCheckpointsItTookBefore(t *testing.T) {
	f := newCheckpointFixture(t)
	f.takeAlpha("premier")
	writeFrame(t, f.repo, "v2\n")
	f.takeAlpha("second")
	f.rename("alpha", "beta")
	writeFrame(t, f.repo, "v3\n")

	if views := f.list("beta"); len(views) != 2 || views[0].Text != "premier" || views[1].Text != "second" {
		t.Fatalf("checkpoints of the renamed session = %+v, want the two it took as alpha", views)
	}
	if _, err := f.run("rewind", "--name", "beta", "--to", "1", "--what", "code"); err != nil {
		t.Fatalf("rewind of the renamed session to a checkpoint taken before the rename: %v", err)
	}
	if got := readFrame(t, f.repo); got != "v1\n" {
		t.Fatalf("frame after rewind = %q, want the v1 of checkpoint 1", got)
	}
}

func TestASessionRenamedToAFreedNameInheritsNoCheckpoint(t *testing.T) {
	f := newCheckpointFixture(t)
	f.takeAlpha("premier")
	f.rename("alpha", "beta")
	gamma := f.addSessionIn("gamma")
	writeFrame(t, gamma, "gamma\n")
	f.rename("gamma", "alpha")

	if views := f.list("alpha"); len(views) != 0 {
		t.Fatalf("the session renamed to alpha lists %+v, the checkpoints of beta", views)
	}
	if _, err := f.run("rewind", "--name", "alpha", "--to", "1", "--what", "code"); !errors.Is(err, checkpoint.ErrNoCheckpoint) {
		t.Fatalf("rewind of the session renamed to alpha: err = %v, want %v", err, checkpoint.ErrNoCheckpoint)
	}
	if got := readFrame(t, gamma); got != "gamma\n" {
		t.Fatalf("the worktree of the session renamed to alpha holds %q, the tree of beta", got)
	}
	if views := f.list("beta"); len(views) != 1 {
		t.Fatalf("beta lists %+v, want its own checkpoint", views)
	}
}

func TestANewSessionNamedLikeAClosedOneInheritsNoCheckpoint(t *testing.T) {
	f := newCheckpointFixture(t)
	f.takeAlpha("premier")
	if _, err := f.st.RemoveSession("alpha"); err != nil {
		t.Fatal(err)
	}
	f.addSessionIn("alpha")

	if views := f.list("alpha"); len(views) != 0 {
		t.Fatalf("the new alpha lists %+v, the checkpoints of the closed alpha", views)
	}
}
