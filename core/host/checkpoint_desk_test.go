package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
)

func TestTheTurnsOfASessionAreListedAndItsFilesBroughtBack(t *testing.T) {
	f := newCheckpointFixture(t)
	f.takeAlpha("ajoute une file")
	writeFrame(t, f.repo, "v2\nv2b\n")

	listed := f.list("alpha")
	if len(listed) != 1 || listed[0].Index != 1 || listed[0].Text != "ajoute une file" {
		t.Fatalf("checkpoints = %+v, want the one that was taken", listed)
	}
	if files := listed[0].Files; len(files) != 1 || files[0].Path != frameFile || files[0].Added != 2 {
		t.Fatalf("files = %+v, want the two lines added to %s", files, frameFile)
	}
	if _, err := f.run("rewind", "--name", "alpha", "--to", "1", "--what", "code"); err != nil {
		t.Fatal(err)
	}
	if got := readFrame(t, f.repo); got != "v1\n" {
		t.Fatalf("the rewind left %q", got)
	}
	if _, err := f.run("undo", "--name", "alpha"); err != nil {
		t.Fatal(err)
	}
	if got := readFrame(t, f.repo); got != "v2\nv2b\n" {
		t.Fatalf("the undo left %q", got)
	}
}

func TestARewindIsRefusedWhileTheTableHoldsATurnOfTheSession(t *testing.T) {
	f := newCheckpointFixture(t)
	f.takeAlpha("avant")
	driver := testDriver(driverNeeds{name: "alpha"})
	if _, claimed := driver.Engine.Claim(); !claimed {
		t.Fatal("the fixture must put a turn in flight")
	}
	f.sessions.register(driver)

	if _, err := f.run("rewind", "--name", "alpha", "--to", "1", "--what", "code"); !errors.Is(err, rewind.ErrTurnInFlight) {
		t.Fatalf("err = %v, want %v", err, rewind.ErrTurnInFlight)
	}
}

func TestARewoundConversationIsRelaunchedAtTheCheckpoint(t *testing.T) {
	f := newCheckpointFixture(t)
	f.says("u1", "u2")
	f.takeAlpha("avant")
	f.says("u1", "u2", "u3")

	if _, err := f.run("rewind", "--name", "alpha", "--to", "1", "--what", "conversation"); err != nil {
		t.Fatal(err)
	}
	f.requireRelaunched("alpha", f.repo, 2)
}

func TestAForkIsASessionOfItsOwnAtTheCheckpoint(t *testing.T) {
	f := newCheckpointFixture(t)
	f.says("u1")
	f.takeAlpha("avant")
	f.says("u1", "u2")
	writeFrame(t, f.repo, "v2\n")

	name, err := f.run("fork", "--name", "alpha", "--to", "1")
	if err != nil {
		t.Fatal(err)
	}
	fork, ok := f.st.FindSession("alpha-fork")
	if !ok || name != fork.Name {
		t.Fatalf("the command answers %q and the state holds %+v, want alpha-fork", name, fork)
	}
	if got := readFrame(t, fork.Worktree); got != "v1\n" {
		t.Fatalf("the fork holds %q, want the files of the checkpoint", got)
	}
	if got := readFrame(t, f.repo); got != "v2\n" {
		t.Fatalf("the source holds %q, want it left alone", got)
	}
	f.requireRelaunched("alpha-fork", fork.Worktree, 1)
}
