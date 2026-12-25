package host

import (
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
)

func TestOneShotDoesNotWaitForAnUnrelatedDaemonWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shared := newPersistWrites(ignoreOverrun)
		end := shared.Begin()
		t.Cleanup(end)

		oneShot := shared.Child()
		messages := clitext.NewMessages()
		started := time.Now()
		awaitOneShotWrites(messages, oneShot, io.Discard, testLanguage())
		if elapsed := time.Since(started); elapsed != 0 {
			t.Fatalf("the one-shot waited %v for a daemon write it did not start, want none", elapsed)
		}
	})
}

func TestProductionOneShotRouteDoesNotWaitForAnUnrelatedDaemonWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sessions := newSessionTable(clitext.NewMessages(), nil, nil)
		end := sessions.persists.Begin()
		t.Cleanup(end)

		oneShot := sessions.oneShotPersists()
		started := time.Now()
		awaitOneShotWrites(sessions.messages, oneShot, io.Discard, testLanguage())
		if elapsed := time.Since(started); elapsed != 0 {
			t.Fatalf("the handoff brief waited %v for a daemon write it did not start, want none", elapsed)
		}
	})
}

func TestOneShotPersistsIsAChildOfTheDaemonTracker(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	oneShot := sessions.oneShotPersists()
	t.Cleanup(oneShot.Begin())
	if sessions.persists.Pending() != 1 || oneShot == sessions.persists {
		t.Fatal("the one-shot of the handoff brief must run on a child of the daemon tracker, not on the tracker itself")
	}
}

func TestContextRuntimeNeverCreatesAOneShotChild(t *testing.T) {
	daemon := newPersistWrites(ignoreOverrun)
	fromContext := daemon.Child()
	created := 0
	newOneShot := func() *inflight.Writes {
		created++
		return daemon.Child()
	}
	ctx := withOneShotSeedRuntime(t.Context(), func() oneShotSeedRuntime {
		return oneShotSeedRuntime{asked: seedDesk(t), persists: fromContext, messages: clitext.NewMessages()}
	})
	runtime := oneShotSeedRuntimeFrom(ctx, clitext.NewMessages(), newOneShot)
	if created != 0 {
		t.Fatalf("a call carrying a runtime in its context created %d one-shot children, want none", created)
	}
	if runtime.persists != fromContext {
		t.Fatal("a call carrying a runtime in its context must keep the runtime's own tracker")
	}
}
