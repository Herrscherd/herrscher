package coordination

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func leadWorkerSessions() []Session {
	return []Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w", Parent: "lead", Worktree: "/wt/w"},
	}
}

func TestMergeDeliversWorkerBranchToLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	worktreesOf(t, c).merge = MergeApplied

	lead, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if lead != "lead" {
		t.Fatalf("lead = %q, want lead", lead)
	}
	if got := worktreesOf(t, c).mergedBranch; got != "session/w" {
		t.Fatalf("merged branch = %q, want session/w", got)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "lead|") || !strings.Contains(seeded[0], "w") {
		t.Fatalf("seeded = %v, want one message to lead mentioning w", seeded)
	}
}

func TestMergeConflictAbortsAndReports(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	f := worktreesOf(t, c)
	f.merge = MergeConflict
	f.mergeConf = []string{"a.go", "b.go"}

	lead, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"})
	if err != nil {
		t.Fatalf("conflict must not be an error: %v", err)
	}
	if lead != "lead" {
		t.Fatalf("lead = %q, want lead", lead)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "conflict") || !strings.Contains(seeded[0], "a.go") {
		t.Fatalf("seeded = %v, want conflict diagnostic listing files", seeded)
	}
}

func TestMergeUpToDateIsNeutral(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	worktreesOf(t, c).merge = MergeUpToDate

	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(seeded) != 1 || !strings.Contains(seeded[0], "already up to date") {
		t.Fatalf("seeded = %v, want an up-to-date message", seeded)
	}
}

func TestMergeRefusesNonChildWorker(t *testing.T) {
	var seeded []string
	sessions := []Session{
		{Name: "lead", Worktree: "/wt/lead"},
		{Name: "w", Parent: "other", Worktree: "/wt/w"},
	}
	c := newTestCoordinator(&fakeCreator{}, nil, true, sessions, &seeded)

	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for non-child worker")
	}
	if worktreesOf(t, c).mergedBranch != "" {
		t.Fatal("MergeInto must not be called on a non-child worker")
	}
}

func TestMergeRefusesDirtyWorker(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	worktreesOf(t, c).cleanBy = map[string]bool{"/wt/lead": true, "/wt/w": false}

	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for dirty worker")
	}
	if worktreesOf(t, c).mergedBranch != "" {
		t.Fatal("MergeInto must not be called when worker is dirty")
	}
}

func TestMergeRefusesDirtyLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	worktreesOf(t, c).cleanBy = map[string]bool{"/wt/lead": false, "/wt/w": true}

	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for dirty lead")
	}
	if worktreesOf(t, c).mergedBranch != "" {
		t.Fatal("MergeInto must not be called when lead is dirty")
	}
}

func TestMergeUnknownWorker(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "lead", Worktree: "/wt/lead"}}, &seeded)
	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "ghost"}); err == nil {
		t.Fatal("expected refusal for unknown worker")
	}
}

func TestMergeUnknownLead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true,
		[]Session{{Name: "w", Parent: "lead", Worktree: "/wt/w"}}, &seeded)
	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal for unknown lead")
	}
}

func TestMergeRefusesWhenTheWorkerBranchCannotBeRead(t *testing.T) {
	var seeded []string
	c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
	fake := worktreesOf(t, c)
	fake.branchErr = errors.New("HEAD detached")

	if _, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"}); err == nil {
		t.Fatal("expected refusal when the worker branch cannot be read")
	}
	if fake.merged {
		t.Fatal("MergeInto must not run without the worker branch")
	}
	if len(seeded) != 0 {
		t.Fatalf("seeded = %v, want no message to the lead", seeded)
	}
}

type slowWorktrees struct {
	*fakeWorktrees

	held    chan struct{}
	running int
	peak    int
	merges  int
}

func (s *slowWorktrees) Merge(context.Context, string, string) (Merge, error) {
	s.running++
	s.merges++
	s.peak = max(s.peak, s.running)
	<-s.held
	s.running--
	return Merge{Outcome: MergeApplied}, nil
}

func slowMerges(c *Coordinator) *slowWorktrees {
	slow := &slowWorktrees{fakeWorktrees: &fakeWorktrees{clean: true}, held: make(chan struct{})}
	c.Worktrees = slow
	return slow
}

func TestMergesNeverOverlap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var seeded []string
		c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
		slow := slowMerges(c)
		const merges = 4
		ended := make(chan error, merges)
		for range merges {
			go func() {
				_, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"})
				ended <- err
			}()
		}
		for range merges {
			synctest.Wait()
			slow.held <- struct{}{}
		}
		for range merges {
			if err := <-ended; err != nil {
				t.Errorf("merge: %v", err)
			}
		}
		if slow.merges != merges || slow.peak != 1 {
			t.Fatalf("%d merges, %d at once, want %d one at a time", slow.merges, slow.peak, merges)
		}
	})
}

func TestAMergeWaitingBehindAnotherEndsWithItsCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var seeded []string
		c := newTestCoordinator(&fakeCreator{}, nil, true, leadWorkerSessions(), &seeded)
		slow := slowMerges(c)
		first := make(chan error, 1)
		go func() {
			_, err := c.Merge(t.Context(), contracts.MergeRequest{FromSession: "lead", Worker: "w"})
			first <- err
		}()
		synctest.Wait()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := c.Merge(ctx, contracts.MergeRequest{FromSession: "lead", Worker: "w"}); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a merge kept waiting past its caller: %v", err)
		}
		if slow.merges != 1 {
			t.Fatalf("%d merges, want only the one that holds the place", slow.merges)
		}
		slow.held <- struct{}{}
		if err := <-first; err != nil {
			t.Fatalf("first merge: %v", err)
		}
	})
}
