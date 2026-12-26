package skillrepo

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

type movingClock struct{ at time.Time }

func (c *movingClock) now() time.Time { return c.at }

func (c *movingClock) advance(d time.Duration) { c.at = c.at.Add(d) }

func newMovingService(t *testing.T, limits Limits, libDir string, clock *movingClock) (*Service, *skilllibrary.Library) {
	t.Helper()
	lib := skilllibrary.Open(libDir, clock.now)
	return NewService(lib, filepath.Join(t.TempDir(), "skill-repos"), limits, clock.now), lib
}

func followedAt(t *testing.T, service *Service, repo string) skilllibrary.Follow {
	t.Helper()
	outcome, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, true))
	if err != nil || outcome.Err != nil {
		t.Fatalf("Follow = %v, outcome %v", err, outcome.Err)
	}
	return outcome.Follow
}

func storedFollow(t *testing.T, lib *skilllibrary.Library, id int) skilllibrary.Follow {
	t.Helper()
	stored, err := lib.Follow(id)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func openedProposalsOf(t *testing.T, lib *skilllibrary.Library, name string) int {
	t.Helper()
	proposals, err := lib.Proposals(name)
	if err != nil {
		t.Fatal(err)
	}
	open := 0
	for index := range proposals {
		if proposals[index].Status == skilllibrary.StatusOpen {
			open++
		}
	}
	return open
}

func changeNotes(t *testing.T, repo, text string) {
	t.Helper()
	writeUpstream(t, repo, "notes", skillBody(text))
	commitUpstream(t, repo, "change notes")
}

func TestReviewLeavesARepositoryCheckedLessThanADayAgo(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	repo := newUpstream(t)
	follow := followedAt(t, service, repo)
	changeNotes(t, repo, "changed within the day")
	clock.advance(24*time.Hour - time.Minute)

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("review = %d outcomes, %v; want none before a day", len(outcomes), err)
	}
	if openedNotesProposals(t, lib) != 0 || !storedFollow(t, lib, follow.ID).Checked.Equal(fixedClock()) {
		t.Fatal("a repository checked less than a day ago was read again")
	}
}

func TestReviewProposesAChangedSkillOnceADayHasPassed(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	repo := newUpstream(t)
	follow := followedAt(t, service, repo)
	changeNotes(t, repo, "changed after a day")
	clock.advance(24 * time.Hour)

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 1 || outcomes[0].Err != nil {
		t.Fatalf("review = %+v, %v; want one clean outcome", outcomes, err)
	}
	if openedNotesProposals(t, lib) != 1 {
		t.Fatal("the changed skill was not proposed")
	}
	notes, err := lib.Get("notes")
	if err != nil {
		t.Fatal(err)
	}
	if notes.Current().Number != 1 {
		t.Fatalf("current version = %d, want the first one kept", notes.Current().Number)
	}
	if !storedFollow(t, lib, follow.ID).Checked.Equal(clock.at) {
		t.Fatal("the review did not record its check")
	}
}

func TestReviewCreatesNoSkillFromANewUpstreamSkill(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	repo := newUpstream(t)
	followedAt(t, service, repo)
	writeUpstream(t, repo, "extra", namedBody("extra", "new upstream"))
	commitUpstream(t, repo, "add extra")
	clock.advance(24 * time.Hour)

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 1 {
		t.Fatalf("review = %d outcomes, %v", len(outcomes), err)
	}
	report := outcomes[0].Report
	if len(report.Created) != 0 || len(report.Announced) != 1 || report.Announced[0] != "extra" {
		t.Fatalf("report = %+v, want extra announced and nothing created", report)
	}
	if _, err := lib.Get("extra"); !errors.Is(err, skilllibrary.ErrUnknownSkill) {
		t.Fatalf("Get(extra) = %v, want ErrUnknownSkill: the review created it", err)
	}
}

func TestReviewKeepsAFailureAsTheCheckAndDoesNotRetryItBeforeADay(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	broken := followedAt(t, service, newUpstream(t))
	gone := storedFollow(t, lib, broken.ID)
	gone.Origin = filepath.Join(t.TempDir(), "gone")
	if err := lib.SaveFollow(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	healthy := gitenvtest.NewRepo(t, "main")
	writeUpstream(t, healthy, "other", namedBody("other", "first"))
	commitUpstream(t, healthy, "add other")
	healthyFollow := followedAt(t, service, healthy)
	writeUpstream(t, healthy, "other", namedBody("other", "changed while the other one is down"))
	commitUpstream(t, healthy, "change other")
	clock.advance(24 * time.Hour)

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 2 {
		t.Fatalf("review = %d outcomes, %v; want both repositories checked", len(outcomes), err)
	}
	if outcomes[0].Err == nil || outcomes[1].Err != nil {
		t.Fatalf("outcomes = %v, %v; want the broken one to fail and the other to pass", outcomes[0].Err, outcomes[1].Err)
	}
	if stored := storedFollow(t, lib, broken.ID); stored.Error != string(FaultCheckout) || !stored.Checked.Equal(clock.at) {
		t.Fatalf("stored failure = %+v, want the reason and the instant of the check", stored)
	}
	if openedProposalsOf(t, lib, "other") != 1 || !storedFollow(t, lib, healthyFollow.ID).Checked.Equal(clock.at) {
		t.Fatal("the healthy repository was not checked after the failure")
	}

	clock.advance(23 * time.Hour)
	outcomes, err = service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("review after a failure = %d outcomes, %v; want none before a day", len(outcomes), err)
	}
}

func TestReviewKeepsItsCadenceAcrossARestart(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	libDir := t.TempDir()
	service, _ := newMovingService(t, DefaultLimits(), libDir, clock)
	repo := newUpstream(t)
	followedAt(t, service, repo)
	clock.advance(time.Hour)

	restarted, _ := newMovingService(t, DefaultLimits(), libDir, clock)
	outcomes, err := restarted.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("review after a restart = %d outcomes, %v; want none within the day", len(outcomes), err)
	}
}

func TestReviewRunsAFollowDatedAfterNowAtOnce(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	follow := followedAt(t, service, newUpstream(t))
	future := storedFollow(t, lib, follow.ID)
	future.Checked = clock.at.Add(48 * time.Hour)
	if err := lib.SaveFollow(context.Background(), future); err != nil {
		t.Fatal(err)
	}

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 1 {
		t.Fatalf("review with a future date = %d outcomes, %v; want the follow reviewed", len(outcomes), err)
	}
	if !storedFollow(t, lib, follow.ID).Checked.Equal(clock.at) {
		t.Fatal("the future date was kept instead of the instant of the review")
	}
}

func TestReviewLeavesARepositoryBusyWhenTheLockIsHeld(t *testing.T) {
	limits := DefaultLimits()
	limits.LockWait = 10 * time.Millisecond
	clock := &movingClock{at: fixedClock()}
	libDir := t.TempDir()
	service, lib := newMovingService(t, limits, libDir, clock)
	follow := followedAt(t, service, newUpstream(t))
	clock.advance(24 * time.Hour)
	if err := os.MkdirAll(service.dir, workDirMode); err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenRoot(service.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestRoot(t, held)
	release, err := filelock.AcquireIn(context.Background(), held, lockName)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("review under a held lock = %d outcomes, %v; want none and no error", len(outcomes), err)
	}
	if stored := storedFollow(t, lib, follow.ID); stored.Error != "" || !stored.Checked.Equal(fixedClock()) {
		t.Fatalf("a busy review recorded something: %+v", stored)
	}
}

func TestReviewOfOneRepositoryDoesNothingWhenACommandCheckedItFirst(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	repo := newUpstream(t)
	follow := followedAt(t, service, repo)
	changeNotes(t, repo, "changed before the command")
	clock.advance(24 * time.Hour)
	if _, err := service.Check(context.Background(), follow.ID, testOptions(t, false)); err != nil {
		t.Fatal(err)
	}
	checkedByCommand := storedFollow(t, lib, follow.ID).Checked
	proposalsAfterCommand := openedNotesProposals(t, lib)

	outcome, reviewed, err := service.reviewOne(context.Background(), follow.ID, allowAll)
	if err != nil || reviewed || outcome.Err != nil {
		t.Fatalf("reviewOne after a command check = %+v, reviewed %v, %v; want nothing redone", outcome, reviewed, err)
	}
	if !storedFollow(t, lib, follow.ID).Checked.Equal(checkedByCommand) || openedNotesProposals(t, lib) != proposalsAfterCommand {
		t.Fatal("the review redid a check the command had just made")
	}
}

func TestReviewStopsAtShutdownWithoutRecordingTheCut(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	follow := followedAt(t, service, newUpstream(t))
	clock.advance(24 * time.Hour)
	cloning := fakeGitThatHangs(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go whenItExists(ctx, cloning, cancel)
	started := time.Now()
	outcomes, err := service.review(ctx, allowAll, attempts{})
	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Fatalf("review took %v after the shutdown, want a quick return", elapsed)
	}
	if err != nil || len(outcomes) != 1 || !errors.Is(outcomes[0].Err, context.Canceled) {
		t.Fatalf("review = %+v, %v; want the cut check reported as cancelled", outcomes, err)
	}
	stored := storedFollow(t, lib, follow.ID)
	if stored.Error != "" || !stored.Checked.Equal(fixedClock()) {
		t.Fatalf("the cut clone was recorded: %+v", stored)
	}
	leftovers, err := filepath.Glob(filepath.Join(service.dir, checkoutPrefix+"*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("checkout leftovers = %v, %v; want none", leftovers, err)
	}
}

func TestReviewWithNoFollowCreatesNoDirectory(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, _ := newMovingService(t, DefaultLimits(), t.TempDir(), clock)

	outcomes, err := service.review(context.Background(), allowAll, attempts{})
	if err != nil || len(outcomes) != 0 {
		t.Fatalf("review with no follow = %d outcomes, %v", len(outcomes), err)
	}
	if _, statErr := os.Stat(service.dir); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("work directory after a review with no follow: %v, want none", statErr)
	}
}

func TestKeepReturnsAtOnceWhenItsContextEnds(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, _ := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		service.Keep(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), func() (skilllibrary.Permit, error) { return allowAll, nil })
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Keep did not return after its context ended")
	}
}
