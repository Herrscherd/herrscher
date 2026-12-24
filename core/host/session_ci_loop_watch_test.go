package host

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/state"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
)

type ciWatch struct {
	st      *state.State
	client  *forgefake.Fake
	watcher *prWatcher
	group   *prGroup
	tasks   []string
}

func newCIWatch(t *testing.T, notices *sessionNotices) *ciWatch {
	t.Helper()
	st := prStateWith(t, state.Session{Person: authz.LocalPersonID, Name: "alpha", PullRequest: forgefake.Number, PullRequestState: contracts.PullRequestOpen})
	messages, lang := clitext.NewMessages(), fixedLanguage(i18n.English)
	h := &ciWatch{st: st, client: &forgefake.Fake{CheckPages: [][]contracts.Check{{forgefake.FailingWithJob(t, "unit")}}}}
	seed := func(_, task string) bool {
		h.tasks = append(h.tasks, task)
		return true
	}
	h.watcher = newSessionPRWatcher(messages, lang, st, coveringGate(t, prFixtureRepository), nil, notices, newReviewLoop(messages, lang, st, seed), seed, func(string, contracts.Notice) bool { return true }, newPRSightings(prwatch.SystemClock()))
	h.group = &prGroup{key: prGroupKey{repo: forgefake.Repo(t).String(), number: forgefake.Number}, forge: h.client, members: map[string]bool{"alpha": true}}
	return h
}

func TestSavingAPullRequestNudgesItsSessionsAndTellsTheFleet(t *testing.T) {
	notices, got := recordedNotices()
	h := newCIWatch(t, notices)
	t.Cleanup(h.watcher.watches.Wait)

	if err := h.watcher.save(h.group)(t.Context(), forgefake.PullAt(t, "1", contracts.ChecksFailed)); err != nil {
		t.Fatal(err)
	}
	h.watcher.watches.Wait()
	if len(h.tasks) != 1 {
		t.Fatalf("nudges = %d after a saved red read, want 1", len(h.tasks))
	}
	if len(*got) != 1 || (*got)[0].Code != contracts.CodeSessionChecksRed {
		t.Fatalf("notices = %+v, want one that says the checks are red", *got)
	}
	requireFleetNotices(t, *got)
}

func TestSaveAndCatchUpDoNotWaitForTheForge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newCIWatch(t, nil)
		h.client.BlockChecks = make(chan struct{})
		var unblock sync.Once
		ctx := t.Context()
		defer h.watcher.watches.Wait()
		defer unblock.Do(func() { close(h.client.BlockChecks) })

		saved := make(chan error, 1)
		go func() { saved <- h.watcher.save(h.group)(ctx, forgefake.PullAt(t, "1", contracts.ChecksFailed)) }()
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
			h.watcher.catchUp(ctx, h.group, "alpha")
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
		h := newCIWatch(t, nil)
		h.client.BlockChecks = make(chan struct{})
		var unblock sync.Once
		ctx := t.Context()
		defer h.watcher.watches.Wait()
		defer unblock.Do(func() { close(h.client.BlockChecks) })
		save := h.watcher.save(h.group)

		if err := save(ctx, forgefake.PullAt(t, "1", contracts.ChecksFailed)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !h.group.saveMu.TryLock() {
			t.Fatal("the save lock is held while the forge is observed")
		}
		h.group.saveMu.Unlock()
		if err := save(ctx, forgefake.PullAt(t, "2", contracts.ChecksFailed)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if h.client.CheckCalls != 1 {
			t.Fatalf("observations started = %d while one is in flight, want 1", h.client.CheckCalls)
		}

		unblock.Do(func() { close(h.client.BlockChecks) })
		synctest.Wait()
		if len(h.tasks) != 1 {
			t.Fatalf("messages = %d, want only the newest head nudged", len(h.tasks))
		}
		if got, _ := h.st.CINudgeOf("alpha"); got.Head != forgefake.Commit(t, "2").String() || got.Attempts != 1 {
			t.Fatalf("record = %+v, want attempt 1 on head 2", got)
		}
	})
}
