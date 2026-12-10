package sessionmove

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestStageSnapshotsReadsABundleNamedLikeAFlag(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		out, err := gitenv.Command(t.Context(), append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init")
	run("update-ref", snapshotRefPrefix+"s", "HEAD")
	run("bundle", "create", "./-b.bundle", snapshotRefPrefix+"s")

	if err := stageSnapshots(t.Context(), dir, "-b.bundle"); err != nil {
		t.Fatal(err)
	}
	run("rev-parse", "--verify", incomingRefPrefix+"s")
}
