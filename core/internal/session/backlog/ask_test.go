package backlog

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type outcome struct {
	reply string
	err   error
}

func askTask(ctx context.Context, fx *fixture) <-chan outcome {
	done := make(chan outcome, 1)
	go func() {
		reply, err := fx.Ask(ctx, Seed{Task: "task", TurnID: "turn-1"})
		done <- outcome{reply, err}
	}()
	synctest.Wait()
	return done
}

func TestAnAskedTaskEndsWithItsOwnOutcome(t *testing.T) {
	for name, test := range map[string]struct {
		settle func(fx *fixture, item Item)
		want   outcome
	}{
		"answered": {func(fx *fixture, item Item) {
			fx.Answer("turn-of-a-person", "not for the caller")
			fx.Answer(item.Event.TurnID, "done")
		}, outcome{reply: "done"}},
		"refused by the budget": {func(fx *fixture, item Item) {
			fx.RefuseTurn(t.Context(), item, pause.Cost)
		}, outcome{err: ErrRefusedBudget}},
		"abandoned": {func(fx *fixture, item Item) {
			fx.Abandon(t.Context(), item)
		}, outcome{err: ErrAbandoned}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fx := newFixture()
				done := askTask(t.Context(), fx)
				test.settle(fx, expectNext(t, fx, "task")[0])
				if got := <-done; got.reply != test.want.reply || !errors.Is(got.err, test.want.err) {
					t.Fatalf("the task ended with %+v, want %+v", got, test.want)
				}
				expectTexts(t, "kept", fx.store.texts())
			})
		})
	}
}

func TestAnAskedTaskNamesTheSessionThatGivesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			if _, err := fx.Ask(ctx, Seed{Task: "task", TurnID: "turn-1", From: "lead"}); !errors.Is(err, ErrTimeout) {
				t.Errorf("ask = %v, want ErrTimeout", err)
			}
		}()
		synctest.Wait()
		if asked := expectNext(t, fx, "task")[0]; eventview.Of(asked.Event).From != "lead" {
			t.Errorf("the task comes from %q, want lead", eventview.Of(asked.Event).From)
		}
	})
}

func TestATaskNobodyAnswersTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		ctx, cancel := context.WithCancel(t.Context())
		done := askTask(ctx, fx)
		cancel()
		if got := <-done; !errors.Is(got.err, ErrTimeout) {
			t.Fatalf("the task ended with %+v, want ErrTimeout", got)
		}
	})
}

func TestATaskAClosedSessionRefusesIsAbandoned(t *testing.T) {
	fx := newFixture()
	fx.Close(t.Context())
	if _, err := fx.Ask(t.Context(), Seed{Task: "task", TurnID: "turn-1"}); !errors.Is(err, turnqueue.ErrClosed) {
		t.Fatalf("ask = %v, want ErrClosed", err)
	}
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), "task")
}
