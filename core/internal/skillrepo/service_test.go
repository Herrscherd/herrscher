package skillrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

func fixedClock() time.Time { return time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC) }

func closeTestRoot(t *testing.T, root *os.Root) {
	t.Helper()
	if err := root.Close(); err != nil {
		t.Error(err)
	}
}

func newFollowOf(t *testing.T, origin string) skilllibrary.Follow {
	t.Helper()
	return skilllibrary.Follow{Origin: origin, Owner: testOwner(t), By: testAuthor(t)}
}

func newService(t *testing.T, limits Limits) (*Service, *skilllibrary.Library, string) {
	t.Helper()
	lib := skilllibrary.Open(t.TempDir(), fixedClock)
	dir := filepath.Join(t.TempDir(), "skill-repos")
	return NewService(lib, dir, limits, fixedClock), lib, dir
}

func TestFetchRefusesARepoLargerThanTheFileLimit(t *testing.T) {
	repo := newUpstream(t)
	limits := DefaultLimits()
	limits.MaxFiles = 1
	writeUpstream(t, repo, "other", skillBody("more"))
	commitUpstream(t, repo, "add other")
	_, err := Fetch(context.Background(), limits, repo, "", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrRepoTooLarge) {
		t.Fatalf("Fetch with one file allowed = %v, want ErrRepoTooLarge", err)
	}
}

func TestFetchRefusesARepoLargerThanTheByteLimit(t *testing.T) {
	repo := newUpstream(t)
	limits := DefaultLimits()
	limits.MaxBytes = 4
	_, err := Fetch(context.Background(), limits, repo, "", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrRepoTooLarge) {
		t.Fatalf("Fetch with four bytes allowed = %v, want ErrRepoTooLarge", err)
	}
}

func TestFetchStopsAtTheCloneTimeoutAsACheckoutFailure(t *testing.T) {
	repo := newUpstream(t)
	limits := DefaultLimits()
	limits.CloneTimeout = time.Nanosecond
	_, err := Fetch(context.Background(), limits, repo, "", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrCheckout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Fetch past its timeout = %v, want ErrCheckout wrapping the deadline", err)
	}
}

func TestServiceRefusesToWaitForALockForever(t *testing.T) {
	limits := DefaultLimits()
	limits.LockWait = 10 * time.Millisecond
	service, _, dir := newService(t, limits)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestRoot(t, root)
	release, err := filelock.AcquireIn(context.Background(), root, lockName)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := service.Unfollow(context.Background(), 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("Unfollow under a held lock = %v, want ErrBusy", err)
	}
}

func TestServiceRemovesCheckoutsLeftByAnInterruptedRun(t *testing.T) {
	service, _, dir := newService(t, DefaultLimits())
	leftover := filepath.Join(dir, checkoutPrefix+"stale")
	if err := os.MkdirAll(filepath.Join(leftover, checkoutDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CheckAll(context.Background(), testOptions(t, false)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("leftover checkout still there: %v", err)
	}
}

func TestServiceFollowRecordsTheFollowAndItsSkillsAndTheInstantOfTheCheck(t *testing.T) {
	repo := newUpstream(t)
	service, lib, _ := newService(t, DefaultLimits())

	outcome, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, true))
	if err != nil || outcome.Err != nil {
		t.Fatalf("Follow = %v, outcome %v", err, outcome.Err)
	}
	stored, err := lib.Follow(outcome.Follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !stored.Checked.Equal(fixedClock()) || stored.Error != "" || !stored.Follows("notes") {
		t.Fatalf("stored follow = %+v, want notes followed and checked at the fixed instant", stored)
	}
}

func TestServiceKeepsTheReasonOfAFailedCheckInTheRecord(t *testing.T) {
	repo := newUpstream(t)
	service, lib, _ := newService(t, DefaultLimits())
	outcome, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, true))
	if err != nil || outcome.Err != nil {
		t.Fatalf("Follow = %v, outcome %v", err, outcome.Err)
	}
	err = os.RemoveAll(repo)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := service.Check(context.Background(), outcome.Follow.ID, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(failed.Err, ErrCheckout) {
		t.Fatalf("check of a vanished repository = %v, want ErrCheckout", failed.Err)
	}
	stored, err := lib.Follow(outcome.Follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Error != string(FaultCheckout) || !stored.Follows("notes") {
		t.Fatalf("stored follow = %+v, want the checkout fault kept and the skills still followed", stored)
	}
}

func TestServiceRefusesAFollowTwiceAtTheSameOrigin(t *testing.T) {
	repo := newUpstream(t)
	service, _, _ := newService(t, DefaultLimits())
	if _, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, false)); err != nil {
		t.Fatal(err)
	}
	_, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, false))
	if !errors.Is(err, skilllibrary.ErrDuplicateFollow) {
		t.Fatalf("second follow = %v, want ErrDuplicateFollow", err)
	}
}

func TestServiceUnfollowKeepsSkillsAndVersions(t *testing.T) {
	repo := newUpstream(t)
	service, lib, _ := newService(t, DefaultLimits())
	outcome, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, true))
	if err != nil || outcome.Err != nil {
		t.Fatalf("Follow = %v, outcome %v", err, outcome.Err)
	}
	err = service.Unfollow(context.Background(), outcome.Follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	skill, err := lib.Get("notes")
	if err != nil {
		t.Fatalf("unfollow removed the skill: %v", err)
	}
	if len(skill.Versions()) != 1 {
		t.Fatalf("versions after unfollow = %d, want 1", len(skill.Versions()))
	}
	follows, err := lib.Follows()
	if err != nil || len(follows) != 0 {
		t.Fatalf("follows after unfollow = %+v, want none", follows)
	}
}

func TestServiceCheckOfAnUnknownFollowChangesNothing(t *testing.T) {
	service, _, _ := newService(t, DefaultLimits())
	_, err := service.Check(context.Background(), 7, testOptions(t, true))
	if !errors.Is(err, skilllibrary.ErrUnknownFollow) {
		t.Fatalf("check of an unknown follow = %v, want ErrUnknownFollow", err)
	}
}

func TestFaultOfMapsTheRefusalsToStableCodes(t *testing.T) {
	if FaultOf(ErrRepoTooLarge) != FaultLarge || FaultOf(ErrCheckout) != FaultCheckout || FaultOf(ErrLocalRelative) != FaultRelative || FaultOf(errors.New("other")) != FaultStorage {
		t.Fatal("FaultOf does not map the refusals to their stable codes")
	}
}

func TestServiceCheckWaitsBoundedByTheLockAndChangesNothing(t *testing.T) {
	limits := DefaultLimits()
	limits.LockWait = 10 * time.Millisecond
	service, lib, dir := newService(t, limits)
	repo := newUpstream(t)
	follow := testFollow(t, lib, repo)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestRoot(t, root)
	release, err := filelock.AcquireIn(context.Background(), root, lockName)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, err = service.Check(context.Background(), follow.ID, testOptions(t, true))
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("Check under a held lock = %v, want ErrBusy", err)
	}
	saved, err := lib.Follow(follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Commit != "" || len(saved.Skills) != 0 || !saved.Checked.IsZero() {
		t.Fatalf("a refused check changed the follow: %+v", saved)
	}
}
