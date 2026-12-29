package sessionforge_test

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type redChecks struct {
	st      *state.State
	client  *forgefake.Fake
	watcher *sessionforge.Watcher
	group   sessionforge.Group
	tasks   []string
	unblock func()
}

func newRedChecks(t *testing.T) *redChecks {
	t.Helper()
	st := sessionforgetest.StateWith(t, &state.Session{PullRequest: forgefake.Number, PullRequestState: contracts.PullRequestOpen})
	client := &forgefake.Fake{CheckPages: [][]forge.Check{{forgefake.FailingWithJob(t, "unit")}}, BlockChecks: make(chan struct{})}
	red := &redChecks{st: st, client: client, unblock: sync.OnceFunc(func() { close(client.BlockChecks) })}
	red.watcher, _ = seedingWatcher(sessionforgetest.Needs(st, client), st, func(_, task string) bool {
		red.tasks = append(red.tasks, task)
		return true
	})
	red.group = red.watcher.Join(client, forgefake.PullRef(t), sessionforgetest.Session)
	return red
}

func (r *redChecks) finish() {
	r.unblock()
	r.watcher.Wait()
}

func TestSaveAndCatchUpDoNotWaitForTheChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		red := newRedChecks(t)
		defer red.finish()
		ctx := t.Context()

		saved := make(chan error, 1)
		go func() { saved <- red.group.Save(ctx, forgefake.PullAt(t, "1", contracts.ChecksFailed)) }()
		select {
		case err := <-saved:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("save waited for the forge")
		}

		caught := make(chan struct{})
		go func() {
			red.group.CatchUp(ctx, sessionforgetest.Session)
			close(caught)
		}()
		select {
		case <-caught:
		case <-time.After(time.Second):
			t.Fatal("catch-up waited for the forge")
		}
	})
}

func TestOneObservationRunsPerPullRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		red := newRedChecks(t)
		defer red.finish()
		ctx := t.Context()

		if err := red.group.Save(ctx, forgefake.PullAt(t, "1", contracts.ChecksFailed)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if red.group.Saving() {
			t.Fatal("the save lock is held while the forge is observed")
		}
		if err := red.group.Save(ctx, forgefake.PullAt(t, "2", contracts.ChecksFailed)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if red.client.CheckCalls != 1 {
			t.Fatalf("observations started = %d while one is in flight, want 1", red.client.CheckCalls)
		}

		red.unblock()
		synctest.Wait()
		if len(red.tasks) != 1 {
			t.Fatalf("messages = %d, want only the newest head nudged", len(red.tasks))
		}
		if got, _ := red.st.CINudgeOf(sessionforgetest.Session); got.Head != forgefake.Commit(t, "2").String() || got.Attempts != 1 {
			t.Fatalf("record = %+v, want attempt 1 on head 2", got)
		}
	})
}
