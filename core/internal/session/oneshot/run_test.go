package oneshot

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

const writeGrace = 5 * time.Second

func TestATurnTheAgentNeverAnsweredReportsWhatStoppedTheAgent(t *testing.T) {
	stopped := errors.New("the backend did not start")
	cases := map[string]struct {
		reply, agent, want error
	}{
		"timeout with a stopped agent":        {backlog.ErrTimeout, stopped, stopped},
		"abandoned with a stopped agent":      {backlog.ErrAbandoned, stopped, stopped},
		"refused budget with a stopped agent": {backlog.ErrRefusedBudget, stopped, backlog.ErrRefusedBudget},
		"timeout alone":                       {backlog.ErrTimeout, nil, backlog.ErrTimeout},
		"abandoned alone":                     {backlog.ErrAbandoned, nil, backlog.ErrAbandoned},
		"timeout with a cancelled agent":      {backlog.ErrTimeout, context.Canceled, backlog.ErrTimeout},
		"abandoned with a cancelled agent":    {backlog.ErrAbandoned, context.Canceled, backlog.ErrAbandoned},
		"an answer":                           {nil, stopped, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := failureOf(tc.reply, tc.agent); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAnAnswerWhoseTurnFailedReportsTheFailure(t *testing.T) {
	failed := &bridge.TurnFailedError{Err: errors.New("refused by the vendor")}
	if err := failureOf(nil, failed); !errors.Is(err, failed) {
		t.Fatalf("error = %v, want the failure of the turn", err)
	}
}

func TestAnAgentEndsTheTurnOnlyWhenNoReplyCame(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ended      error
		wantCancel bool
	}{
		{name: "a failed turn still hands its reply back", ended: &bridge.TurnFailedError{Err: errors.New("refused by the vendor")}},
		{name: "an agent that cannot start hands no reply", ended: errors.New("no model"), wantCancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				turnCtx, cancelTurn := context.WithCancel(t.Context())
				defer cancelTurn()
				answer := func(context.Context, chan contracts.Event, chan contracts.Event) error { return tc.ended }
				agent := startAgent(t.Context(), cancelTurn, answer, make(chan contracts.Event), make(chan contracts.Event))
				defer agent.stop()
				synctest.Wait()
				if cancelled := turnCtx.Err() != nil; cancelled != tc.wantCancel {
					t.Fatalf("cancelled = %t, want %t", cancelled, tc.wantCancel)
				}
				if err := <-agent.ended; !errors.Is(err, tc.ended) {
					t.Fatalf("the agent ended with %v, want %v", err, tc.ended)
				}
			})
		})
	}
}

func TestAnAgentIsNoLongerAwaitedOnceTheContextIsDone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		started := time.Now()
		ended, err := agentRun{ended: make(chan error)}.endWithin(ctx, time.Hour)
		if ended || err != nil {
			t.Fatalf("ended = %t, %v, want an agent that has not ended", ended, err)
		}
		if waited := time.Since(started); waited != 0 {
			t.Fatalf("the agent was awaited %v after the context was done", waited)
		}
	})
}

func TestATurnAwaitsItsWritesBeforeItReturns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writes := inflight.NewWrites(writeGrace)
		end := writes.Begin()
		release := time.AfterFunc(200*time.Millisecond, end)
		defer release.Stop()

		started := time.Now()
		Needs{Writes: writes, Warn: unheard}.awaitWrites()
		if elapsed := time.Since(started); elapsed != 200*time.Millisecond {
			t.Fatalf("the turn returned after %v, want the 200ms its write takes", elapsed)
		}
	})
}

func TestATurnGivesUpOnAStuckWriteAfterItsGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writes := inflight.NewWrites(writeGrace)
		end := writes.Begin()
		defer end()
		var heard warnings

		started := time.Now()
		Needs{Writes: writes, Warn: heard.warn}.awaitWrites()
		if elapsed := time.Since(started); elapsed != writeGrace {
			t.Fatalf("the turn waited %v for a stuck write, want %v", elapsed, writeGrace)
		}
		if len(heard.told) != 1 || heard.told[0].key != clitext.WarnPersistOverrun || heard.told[0].params[clitext.ParamGrace] != writeGrace.String() {
			t.Fatalf("warnings = %+v, want the overrun told once with its grace", heard.told)
		}
	})
}

func TestATurnDoesNotWaitForAWriteItDidNotStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shared := inflight.NewWrites(writeGrace)
		end := shared.Begin()
		defer end()

		started := time.Now()
		Needs{Writes: shared.Child(), Warn: unheard}.awaitWrites()
		if elapsed := time.Since(started); elapsed != 0 {
			t.Fatalf("the turn waited %v for a write it did not start, want none", elapsed)
		}
	})
}

func TestTheConsolidationRunsWithTheGateShut(t *testing.T) {
	gate := NewGate("window", unheard)
	consolidated, delivered := false, false
	needs := Needs{Warn: unheard, Consolidate: func(context.Context) error {
		consolidated = true
		gate.Admit(clitext.SeedLateEvent, func() { delivered = true })
		return nil
	}}
	needs.consolidate(t.Context(), Turn{Session: "window"}, gate)
	if !consolidated {
		t.Fatal("the memory of the turn was not consolidated")
	}
	if delivered {
		t.Fatal("an event reached the session during the consolidation: the gate must be shut before")
	}
}

func TestAFailedConsolidationIsToldWithItsCauseAndItsSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		full := errors.New("disk full")
		var heard warnings
		needs := Needs{Warn: heard.warn, Consolidate: func(context.Context) error {
			time.Sleep(1500 * time.Millisecond)
			return full
		}}
		needs.consolidate(t.Context(), Turn{Session: "solo"}, NewGate("solo", heard.warn))
		if len(heard.told) != 1 {
			t.Fatalf("warnings = %+v, want one", heard.told)
		}
		told := heard.told[0]
		if told.key != clitext.SeedConsolidate || !errors.Is(told.cause, full) {
			t.Fatalf("warning = %+v, want the failed consolidation with its cause", told)
		}
		if told.params[clitext.ParamName] != "solo" || told.params[clitext.ParamElapsed] != "1.5s" {
			t.Fatalf("params = %v, want the session and the time spent", told.params)
		}
	})
}
