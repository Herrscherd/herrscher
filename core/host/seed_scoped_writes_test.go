package host

import (
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestOneShotDoesNotWaitForAnUnrelatedDaemonWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shared := newPersistWrites()
		end := shared.begin()
		t.Cleanup(end)

		oneShot := shared.child()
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
		sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
		end := sessions.persists.begin()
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
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	oneShot := sessions.oneShotPersists()
	if oneShot == sessions.persists || oneShot.parent != sessions.persists {
		t.Fatal("the one-shot of the handoff brief must run on a child of the daemon tracker, not on the tracker itself")
	}
}

func TestContextRuntimeNeverCreatesAOneShotChild(t *testing.T) {
	daemon := newPersistWrites()
	fromContext := daemon.child()
	created := 0
	newOneShot := func() *persistWrites {
		created++
		return daemon.child()
	}
	ctx := withOneShotSeedRuntime(t.Context(), func() oneShotSeedRuntime {
		return oneShotSeedRuntime{desk: seedDesk(t), persists: fromContext, messages: clitext.NewMessages(), cliMessages: clitext.NewMessages()}
	})
	runtime := oneShotSeedRuntimeFrom(ctx, clitext.NewMessages(), clitext.NewMessages(), newOneShot)
	if created != 0 {
		t.Fatalf("a call carrying a runtime in its context created %d one-shot children, want none", created)
	}
	if runtime.persists != fromContext {
		t.Fatal("a call carrying a runtime in its context must keep the runtime's own tracker")
	}
}

func TestOneShotWriteIsSeenByTheDaemonStop(t *testing.T) {
	shared := newPersistWrites()
	oneShot := shared.child()
	end := oneShot.begin()
	if shared.group.pending() != 1 {
		t.Fatal("a write started by the one-shot is not in the daemon's group: a stop would not wait for it")
	}
	end()
	if shared.group.pending() != 0 {
		t.Fatal("the one-shot write did not leave the daemon's group when it ended")
	}
}
