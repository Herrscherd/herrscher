package issuetrigger_test

import (
	"context"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	watchTick   = time.Minute
	watchPeriod = 10 * time.Minute
	halfTick    = watchTick / 2
	watchedRepo = "forge.example.test/Herrscherd/herrscher"
)

type countedForge struct {
	opens atomic.Int32
	fails atomic.Int32
}

func (c *countedForge) open(context.Context, issuetrigger.Target) (forge.Forge, error) {
	c.opens.Add(1)
	if c.fails.Add(-1) >= 0 {
		return nil, errForgeDown
	}
	return &fakeForge{}, nil
}

func watchedTargets(t *testing.T) []issuetrigger.Target {
	t.Helper()
	targets, err := issuetrigger.Targets(map[string]config.IssueTriggerConfig{
		watchedRepo: {Labels: []string{"ready"}, Period: watchPeriod.String()},
	})
	if err != nil {
		t.Fatal(err)
	}
	return targets
}

func watching(t *testing.T, open issuetrigger.Opener, targets []issuetrigger.Target) *issuetrigger.Poller {
	t.Helper()
	return issuetrigger.NewPoller(issuetrigger.Needs{
		Store:   state.NewState(filepath.Join(t.TempDir(), "state.json")),
		Open:    open,
		Now:     time.Now,
		Log:     slog.New(slog.DiscardHandler),
		Targets: targets,
	})
}

func TestARepositoryIsReadOnlyWhenItsPeriodPassed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codeForge := &countedForge{}
		go watching(t, codeForge.open, watchedTargets(t)).Run(t.Context(), watchTick)
		time.Sleep(watchPeriod + halfTick)
		if got := codeForge.opens.Load(); got != 1 {
			t.Fatalf("reads inside the period = %d, want 1", got)
		}
		time.Sleep(watchTick)
		if got := codeForge.opens.Load(); got != 2 {
			t.Fatalf("reads after the period = %d, want 2", got)
		}
	})
}

func TestAFailedReadIsRetriedOnTheNextTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		codeForge := &countedForge{}
		codeForge.fails.Store(1)
		go watching(t, codeForge.open, watchedTargets(t)).Run(t.Context(), watchTick)
		time.Sleep(2*watchTick + halfTick)
		if got := codeForge.opens.Load(); got != 2 {
			t.Fatalf("reads = %d, want the failed one retried a tick later", got)
		}
	})
}

func TestARepositoryIsNotReadTwiceAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var opens atomic.Int32
		stuck := func(ctx context.Context, _ issuetrigger.Target) (forge.Forge, error) {
			opens.Add(1)
			select {
			case <-time.After(3 * watchTick):
			case <-ctx.Done():
			}
			return nil, errForgeDown
		}
		go watching(t, stuck, watchedTargets(t)).Run(t.Context(), watchTick)
		time.Sleep(3*watchTick + halfTick)
		if got := opens.Load(); got != 1 {
			t.Fatalf("reads = %d while the first one is under way, want 1", got)
		}
	})
}

func TestTheWatchWaitsForItsReadsWhenItStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var finished atomic.Bool
		slow := func(ctx context.Context, _ issuetrigger.Target) (forge.Forge, error) {
			<-ctx.Done()
			time.Sleep(time.Second)
			finished.Store(true)
			return nil, ctx.Err()
		}
		ctx, stop := context.WithTimeout(t.Context(), watchTick+halfTick)
		defer stop()
		watching(t, slow, watchedTargets(t)).Run(ctx, watchTick)
		if !finished.Load() {
			t.Fatal("the watch returned while a read was still under way")
		}
	})
}

func TestWithoutATargetTheWatchReturnsAtOnce(t *testing.T) {
	watching(t, nil, nil).Run(t.Context(), time.Hour)
}

func TestNoTriggerIsConfiguredByDefault(t *testing.T) {
	targets, err := issuetrigger.Targets(nil)
	if err != nil || len(targets) != 0 {
		t.Fatalf("targets = %v, err = %v, want none by default", targets, err)
	}
}

func TestTheTargetsFollowTheConfiguredTriggers(t *testing.T) {
	targets, err := issuetrigger.Targets(map[string]config.IssueTriggerConfig{
		"forge.example.test/Herrscherd/b": {Mentions: []string{" alice "}, Agent: "builder"},
		"forge.example.test/Herrscherd/a": {Labels: []string{" ready "}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || targets[0].Repo.String() != "forge.example.test/Herrscherd/a" {
		t.Fatalf("targets = %+v, want the repositories sorted", targets)
	}
	if targets[0].Period != config.DefaultIssuePeriod || len(targets[0].Filters) != 1 || targets[0].Filters[0].Key() != "label:ready" {
		t.Fatalf("first target = %+v, want the default period and the trimmed label", targets[0])
	}
	if targets[1].Agent != "builder" || targets[1].Filters[0].Key() != "mention:alice" {
		t.Fatalf("second target = %+v, want the mention filter and its agent", targets[1])
	}
}

func TestAClaimWhoseSessionNeverOpenedIsReleased(t *testing.T) {
	h := newHarness(t, false)
	repo := h.target.Repo.String()
	for number, session := range map[int]string{1: "issue-lost-1", 2: "issue-kept-2"} {
		if _, err := h.store.ClaimIssue(repo, number, session); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.store.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "issue-kept-2"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.poller.ReleaseOrphans(); err != nil {
		t.Fatal(err)
	}
	if claimed, err := h.store.ClaimIssue(repo, 1, "issue-lost-1"); err != nil || !claimed {
		t.Fatalf("claimed = %v, err = %v; the orphan claim must be released", claimed, err)
	}
	if claimed, err := h.store.ClaimIssue(repo, 2, "issue-kept-2"); err != nil || claimed {
		t.Fatalf("claimed = %v, err = %v; a claim with a live session must stay", claimed, err)
	}
}
