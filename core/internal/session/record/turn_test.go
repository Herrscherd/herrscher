package record

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/timeline"
)

var errRefused = errors.New("write refused")

func TestATurnIsMarkedBeforeItsMessageAndSettledAfterItsReply(t *testing.T) {
	fx := newFixture()
	turn := fx.Open(t.Context(), Prompt{TurnID: "t1", Text: "bonjour"})
	turn.Begin()
	done := reply("salut")
	eventview.Of(done).Resume = "token"
	fx.finish(t.Context(), turn, done)
	fx.expectSteps(t, "opened t1 bonjour", "message", "traced", "finished t1 token", "spent", stepReply, stepSettled)
}

func TestTheMessageOfATurnCarriesWhereItComesFrom(t *testing.T) {
	fx := newFixture()
	from := exchange.Exchange{From: "lead", Genre: exchange.Brief}
	turn := fx.Open(t.Context(), Prompt{TurnID: "t1", Origin: "terminal", Exchange: from, Text: "bonjour"})
	fx.finish(t.Context(), turn, reply("salut"))
	if len(fx.lines) != 2 {
		t.Fatalf("lines = %+v, want the message then the reply", fx.lines)
	}
	message, answer := fx.lines[0], fx.lines[1]
	if message.Speaker != Person || message.Origin != "terminal" || message.Exchange != from || message.TurnID != "t1" || !message.At.Equal(fx.now) {
		t.Errorf("message = %+v", message)
	}
	if answer.Speaker != Agent || answer.Origin != "" || answer.Exchange != (exchange.Exchange{}) || answer.TurnID != "t1" {
		t.Errorf("reply = %+v", answer)
	}
}

func TestAReplyKeepsWhatTheTurnUsed(t *testing.T) {
	fx := newFixture()
	turn := fx.Pick("t1")
	turn.Begin()
	turn.Observe(toolCall("a", contracts.ToolCallStarted))
	turn.Observe(contracts.Event{TokensIn: 5, CacheRead: 6, CacheCreate: 7})
	turn.Observe(toolCall("a", contracts.ToolCallSucceeded))
	fx.now = fx.now.Add(3 * time.Second)
	event := reply("salut")
	eventview.Of(event).TokensIn, eventview.Of(event).Tokens, eventview.Of(event).CacheRead, eventview.Of(event).CacheCreate = 1000, 20, 30, 40
	event = turn.End(t.Context(), event)
	turn.Reply(t.Context(), event, "salut !")

	if turn.Context() != 18 {
		t.Errorf("context = %d, want 18, the last prompt seen during the turn", turn.Context())
	}
	line := fx.lines[0]
	if want := (Tokens{In: 1000, Out: 20, CacheRead: 30, CacheCreate: 40, Context: 18}); line.Tokens != want {
		t.Errorf("tokens = %+v, want %+v", line.Tokens, want)
	}
	if line.Cost != 1 || line.Took != 3*time.Second || line.Displayed != "salut !" || len(line.Calls) != 1 {
		t.Errorf("reply = %+v", line)
	}
	if spent := fx.spent[0]; spent.Model != "opal" || spent.Event.Cost != 1 || len(spent.Calls) != 1 {
		t.Errorf("spent = %+v", spent)
	}
	trace := fx.traces[0]
	if trace.Vendor != "oak" || trace.Model != "opal" || trace.Ended.Sub(trace.Started) != 3*time.Second || trace.Abandoned || len(trace.Calls) != 1 {
		t.Errorf("trace = %+v", trace)
	}
}

func TestTheContextOfASilentTurnIsReadOnItsLastEvent(t *testing.T) {
	fx := newFixture()
	turn := fx.Pick("t1")
	event := reply("salut")
	eventview.Of(event).TokensIn, eventview.Of(event).CacheRead = 10, 5
	fx.finish(t.Context(), turn, event)
	if turn.Context() != 15 {
		t.Fatalf("context = %d, want 15", turn.Context())
	}
}

func TestATurnThatSaysNothingWritesNoLine(t *testing.T) {
	fx := newFixture()
	fx.finish(t.Context(), fx.Pick("t1"), reply(""))
	fx.expectSteps(t, "traced", "finished t1 ", "spent", stepSettled)
}

func TestATurnIsSettledOnlyOnceItsLinesAreWritten(t *testing.T) {
	never := func(Line) bool { return false }
	isReply := func(line Line) bool { return line.Speaker == Agent }
	isInterruption := func(line Line) bool { return line.Interrupted }
	cases := map[string]struct {
		text    string
		outcome contracts.TurnOutcome
		refused func(Line) bool
		want    []string
	}{
		"completed":                           {text: "fini", refused: never, want: []string{stepReply, stepSettled}},
		"completed, reply refused":            {text: "fini", refused: isReply},
		"interrupted":                         {text: "demi", outcome: contracts.TurnInterrupted, refused: never, want: []string{stepReply, stepInterrupt, stepSettled}},
		"interrupted, silent":                 {outcome: contracts.TurnInterrupted, refused: never, want: []string{stepInterrupt, stepSettled}},
		"interrupted, reply refused":          {text: "demi", outcome: contracts.TurnInterrupted, refused: isReply},
		"interrupted, notice refused":         {text: "demi", outcome: contracts.TurnInterrupted, refused: isInterruption, want: []string{stepReply}},
		"interrupted, silent, notice refused": {outcome: contracts.TurnInterrupted, refused: isInterruption},
		"failed":                              {text: "erreur", outcome: contracts.TurnFailed, refused: never, want: []string{stepReply, stepSettled}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fx := newFixture()
			fx.refuse = func(line Line) error {
				if tc.refused(line) {
					return errRefused
				}
				return nil
			}
			event := reply(tc.text)
			eventview.Of(event).Outcome = tc.outcome
			event = fx.Pick("t1").End(t.Context(), event)
			fx.steps = nil
			turn := fx.Pick("t1")
			turn.Reply(t.Context(), event, eventview.Of(event).Text)
			fx.expectSteps(t, append([]string{"spent"}, tc.want...)...)
		})
	}
}

func TestAnInterruptedTurnMarksItsTokenAsInterrupted(t *testing.T) {
	fx := newFixture()
	event := reply("demi")
	eventview.Of(event).Outcome, eventview.Of(event).Resume = contracts.TurnInterrupted, "token"
	fx.Pick("t1").End(t.Context(), event)
	fx.expectSteps(t, "traced", "interrupted t1 token")
}

func TestAnAbandonedTurnLeavesItsInterruption(t *testing.T) {
	cases := map[string]struct {
		stopped bool
		open    func(*fixture) *Turn
		want    []string
	}{
		"message":                          {open: opened, want: []string{"traced", stepInterrupt, stepSettled}},
		"message, while the session stops": {stopped: true, open: opened, want: []string{"traced"}},
		"choice in a menu":                 {open: func(fx *fixture) *Turn { return fx.Pick("t1") }, want: []string{"traced"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fx := newFixture()
			turn := tc.open(fx)
			turn.Begin()
			fx.steps = nil
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			if tc.stopped {
				stop()
			}
			turn.Abandon(ctx)
			fx.expectSteps(t, tc.want...)
			if !fx.traces[0].Abandoned {
				t.Fatal("the trace does not say that the turn was abandoned")
			}
		})
	}
}

func opened(fx *fixture) *Turn {
	return fx.Open(context.Background(), Prompt{TurnID: "t1", Text: "bonjour"})
}

func TestAnAbandonedTurnKeepsItsMarkWhenItsInterruptionIsRefused(t *testing.T) {
	fx := newFixture()
	turn := opened(fx)
	fx.steps = nil
	fx.refuse = func(Line) error { return errRefused }
	turn.Abandon(t.Context())
	if slices.Contains(fx.steps, stepSettled) {
		t.Fatalf("steps = %q, the mark must stay open", fx.steps)
	}
}

func TestAMessageThatCannotBeWrittenIsLogged(t *testing.T) {
	fx := newFixture()
	fx.refuse = func(Line) error { return errRefused }
	opened(fx)
	if !strings.Contains(fx.logs.String(), errRefused.Error()) {
		t.Fatalf("log = %q, want the refused write", fx.logs.String())
	}
}

func TestToolCallsPastTheBoundAreLoggedAndNotKept(t *testing.T) {
	fx := newFixture()
	turn := fx.Pick("t1")
	for index := range timeline.MaxCalls + 1 {
		turn.Observe(toolCall(strconv.Itoa(index), contracts.ToolCallStarted))
	}
	fx.finish(t.Context(), turn, reply("fini"))
	if kept := len(fx.lines[0].Calls); kept != timeline.MaxCalls {
		t.Errorf("calls kept = %d, want %d", kept, timeline.MaxCalls)
	}
	if !strings.Contains(fx.logs.String(), "past the bound") {
		t.Errorf("log = %q, want the calls that were dropped", fx.logs.String())
	}
}
