package host

import (
	"context"
	"errors"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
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

func TestTheHubHandsItselfToTheCommandsThatLaunchSessions(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, reg: reg})
	var failures []error
	var launcher sessionstore.Launcher
	fork := contracts.Leaf(sessionLeafNames(&failures)("fork"), contracts.EffectWrite, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		launcher, _ = launcherFrom(ctx)
		return contracts.DataResult("forked"), nil
	}).Bound(sessionSpawnLimit).Reconciled(false)
	if err := reg.MountNative(contracts.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, fork)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	if _, err := h.Dispatch(WithLocalOperator(t.Context()), []string{nsSession, "fork"}); err != nil {
		t.Fatal(err)
	}
	if launcher != sessionstore.Launcher(h) {
		t.Fatalf("session fork ran with the launcher %v, want the hub", launcher)
	}
}
