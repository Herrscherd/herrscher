package skillrepo

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func allowRights() (skilllibrary.Permit, error) { return allowAll, nil }

func fakeGitThatHangs(t *testing.T) string {
	t.Helper()
	started := filepath.Join(t.TempDir(), "started")
	fakeGit(t, ": > \""+started+"\"\nexec sleep 30\n")
	return started
}

func whenItExists(ctx context.Context, path string, act func()) {
	poll := time.NewTicker(5 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
			if _, err := os.Stat(path); err == nil {
				act()
				return
			}
		}
	}
}

func TestCheckCutByACallerWithACustomCauseRecordsNothing(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	follow := followedAt(t, service, newUpstream(t))
	clock.advance(24 * time.Hour)
	started := fakeGitThatHangs(t)

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	go whenItExists(ctx, started, func() { cancel(errors.New("the caller left")) })
	outcome, err := service.Check(ctx, follow.ID, testOptions(t, false))
	if err != nil || outcome.Err == nil {
		t.Fatalf("Check = %+v, %v; want the cut check reported", outcome, err)
	}
	if stored := storedFollow(t, lib, follow.ID); stored.Error != "" || !stored.Checked.Equal(fixedClock()) {
		t.Fatalf("the check cut by its caller was recorded: %+v", stored)
	}
}

func TestCheckCancelledWhileItProposesRecordsNothing(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, lib := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	repo := newUpstream(t)
	follow := followedAt(t, service, repo)
	changeNotes(t, repo, "changed while the check runs")
	clock.advance(24 * time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := testOptions(t, false)
	opts.Permit = func(skilllibrary.Skill) error {
		cancel()
		return nil
	}
	outcome, err := service.Check(ctx, follow.ID, opts)
	if err != nil || outcome.Err == nil {
		t.Fatalf("Check = %+v, %v; want the cancelled check reported", outcome, err)
	}
	if stored := storedFollow(t, lib, follow.ID); stored.Error != "" || !stored.Checked.Equal(fixedClock()) {
		t.Fatalf("a check cancelled while it proposed was recorded: %+v", stored)
	}
}

func TestReviewTriesAFollowWhoseStoreWriteFailsOncePerDay(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the directory mode this test relies on")
	}
	clock := &movingClock{at: fixedClock()}
	libDir := t.TempDir()
	service, _ := newMovingService(t, DefaultLimits(), libDir, clock)
	followedAt(t, service, newUpstream(t))
	clock.advance(24 * time.Hour)
	if err := os.Chmod(libDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(libDir, 0o700); err != nil {
			t.Error(err)
		}
	})

	var logged bytes.Buffer
	loop := &reviewer{service: service, log: slog.New(slog.NewTextHandler(&logged, nil)), rights: allowRights, tried: attempts{}}
	loop.pass(context.Background())
	loop.pass(context.Background())
	if n := strings.Count(logged.String(), "could not be checked"); n != 1 {
		t.Fatalf("warnings over two passes = %d, want one clone and one warning:\n%s", n, logged.String())
	}
}

func TestReviewSkipsAFollowRemovedBeforeItsLock(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	service, _ := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
	follow := followedAt(t, service, newUpstream(t))
	clock.advance(24 * time.Hour)
	const removed = 999

	outcomes, err := service.reviewEach(context.Background(), []int{removed, follow.ID}, allowAll, attempts{})
	if err != nil || len(outcomes) != 1 || outcomes[0].Follow.ID != follow.ID || outcomes[0].Err != nil {
		t.Fatalf("reviewEach = %+v, %v; want the remaining follow reviewed past the removed one", outcomes, err)
	}
}

func TestReviewLogsOnlyTheFaultOfAFollowThatCannotBeChecked(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	libDir := t.TempDir()
	service, lib := newMovingService(t, DefaultLimits(), libDir, clock)
	broken := followedAt(t, service, newUpstream(t))
	gone := filepath.Join(t.TempDir(), "gone")
	stored := storedFollow(t, lib, broken.ID)
	stored.Origin = gone
	if err := lib.SaveFollow(context.Background(), stored); err != nil {
		t.Fatal(err)
	}
	clock.advance(24 * time.Hour)

	var logged bytes.Buffer
	loop := &reviewer{service: service, log: slog.New(slog.NewTextHandler(&logged, nil)), rights: allowRights, tried: attempts{}}
	loop.pass(context.Background())
	out := logged.String()
	if !strings.Contains(out, "could not be checked") || !strings.Contains(out, "fault=") {
		t.Fatalf("log = %q, want the classed fault of the failed follow", out)
	}
	for _, secret := range []string{gone, libDir, service.dir} {
		if strings.Contains(out, secret) {
			t.Fatalf("log leaks %q: %s", secret, out)
		}
	}
}

func TestReviewWarnsOnceWhenTheFollowsCannotBeRead(t *testing.T) {
	clock := &movingClock{at: fixedClock()}
	libDir := t.TempDir()
	service, _ := newMovingService(t, DefaultLimits(), libDir, clock)
	followedAt(t, service, newUpstream(t))
	if err := os.WriteFile(filepath.Join(libDir, "follows.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	var logged bytes.Buffer
	loop := &reviewer{service: service, log: slog.New(slog.NewTextHandler(&logged, nil)), rights: allowRights, tried: attempts{}}
	loop.pass(context.Background())
	loop.pass(context.Background())
	out := logged.String()
	if n := strings.Count(out, "could not be read"); n != 1 {
		t.Fatalf("unreadable warnings over two passes = %d, want 1:\n%s", n, out)
	}
	for _, secret := range []string{libDir, service.dir} {
		if strings.Contains(out, secret) {
			t.Fatalf("log leaks %q: %s", secret, out)
		}
	}
}

func TestKeepReviewsAtOneMinuteThenEveryTenMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clock := &movingClock{at: fixedClock()}
		service, _ := newMovingService(t, DefaultLimits(), t.TempDir(), clock)
		var passes atomic.Int32
		rights := func() (skilllibrary.Permit, error) {
			passes.Add(1)
			return allowRights()
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			service.Keep(ctx, slog.New(slog.DiscardHandler), rights)
		}()
		start := time.Now()
		expect := func(offset time.Duration, want int32) {
			time.Sleep(time.Until(start.Add(offset)))
			synctest.Wait()
			if got := passes.Load(); got != want {
				t.Fatalf("%v after the start: %d reviews, want %d", offset, got, want)
			}
		}
		expect(reviewFirstPass-time.Second, 0)
		expect(reviewFirstPass+time.Second, 1)
		expect(reviewEvery-time.Second, 1)
		expect(reviewEvery+time.Second, 2)
		expect(2*reviewEvery+time.Second, 3)
		cancel()
		<-done
	})
}
