package turn

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/timeline"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestATurnGoesFromItsMessageToItsReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		if asked := fx.hearing(t); asked.Body.Type() != contracts.EventInput || textOf(asked) != "hello" || asked.TurnID != "turn-1" {
			t.Fatalf("the agent heard %+v, want the message of turn-1", asked)
		}
		fx.say(reply("done"))
		if shown := fx.shown(contracts.EventReply); len(shown) != 1 || textOf(shown[0]) != "done" {
			t.Fatalf("replies shown = %+v, want the one of the agent", shown)
		}
		if len(fx.lines) != 2 || fx.lines[0].Text != "hello" || fx.lines[1].Speaker != record.Agent || fx.lines[1].TurnID != "turn-1" {
			t.Fatalf("lines = %+v, want the message then the reply of turn-1", fx.lines)
		}
	})
}

func TestATurnShowsWhileItRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		if _, open := fx.StartedAt(); open || fx.Working() {
			t.Fatal("a session at rest shows a turn")
		}
		opened := time.Now()
		fx.send(t, message("hello"))
		fx.hearing(t)
		if since, open := fx.StartedAt(); !open || !since.Equal(opened) || !fx.Working() {
			t.Fatalf("open since %v (%v), want a turn open since %v", since, open, opened)
		}
		fx.say(reply("done"))
		if _, open := fx.StartedAt(); open || fx.Working() {
			t.Fatal("a finished turn still shows")
		}
	})
}

func TestTheActivityIsTheLastThoughtOrStatusOfTheRunningTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("first"))
		fx.hearing(t)
		for _, step := range []struct {
			event contracts.Event
			want  string
		}{
			{contracts.Event{Body: contracts.ThinkingEvent{Text: " je lis le dépôt\n"}}, "je lis le dépôt"},
			{contracts.Event{Body: contracts.ChunkEvent{Text: "texte de la réponse"}}, "je lis le dépôt"},
			{contracts.Event{Body: contracts.StatusTextEvent{Text: "  "}}, "je lis le dépôt"},
			{contracts.Event{Body: contracts.StatusTextEvent{Text: "go test"}}, "go test"},
		} {
			fx.say(step.event)
			if got, busy := fx.Activity(); !busy || got != step.want {
				t.Fatalf("activity = %q (%v) after %+v, want %q", got, busy, step.event, step.want)
			}
		}
		fx.say(reply("done"))
		if got, busy := fx.Activity(); busy {
			t.Fatalf("activity = %q after the turn, want nothing", got)
		}
		fx.send(t, message("second"))
		fx.hearing(t)
		if got, busy := fx.Activity(); busy {
			t.Fatalf("activity = %q before any event of the new turn, want nothing", got)
		}
	})
}

func TestTheActivityIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		fx.hearing(t)
		fx.say(contracts.Event{Body: contracts.ThinkingEvent{Text: strings.Repeat("a", timeline.MaxFieldBytes*3)}})
		if got, busy := fx.Activity(); !busy || len(got) > timeline.MaxFieldBytes {
			t.Fatalf("activity holds %d bytes (%v), want at most %d", len(got), busy, timeline.MaxFieldBytes)
		}
	})
}

func TestTurnsRunOneAfterTheOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("first"))
		fx.send(t, message("second"))
		if asked := fx.hearing(t); textOf(asked) != "first" {
			t.Fatalf("the agent heard %q, want the first message", textOf(asked))
		}
		fx.hearsNothing(t)
		fx.say(reply("one"))
		if asked := fx.hearing(t); textOf(asked) != "second" {
			t.Fatalf("the agent heard %q, want the second message", textOf(asked))
		}
	})
}

func TestAClaimedSessionStartsNoTurnAndDoesNotShowAsWorking(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		release, claimed := fx.Claim()
		if !claimed {
			t.Fatal("a session at rest refuses a claim")
		}
		if _, again := fx.Claim(); again {
			t.Fatal("a claimed session was claimed twice")
		}
		if fx.Working() {
			t.Fatal("a claim shows as a running turn")
		}
		fx.send(t, message("hello"))
		fx.hearsNothing(t)
		release()
		synctest.Wait()
		fx.hearing(t)
		if _, late := fx.Claim(); late {
			t.Fatal("a session was claimed during its turn")
		}
	})
}

func TestRestIsReachedOnceTheTurnEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		rested := make(chan struct{})
		go func() {
			defer close(rested)
			fx.AwaitRest(t.Context())
		}()
		synctest.Wait()
		select {
		case <-rested:
			t.Fatal("the session is at rest during a turn")
		default:
		}
		fx.say(reply("done"))
		<-rested
	})
}

func TestAStoppedEngineGivesUpTheMessageItTookAndTheOnesThatWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		stop := fx.start(t)
		if _, claimed := fx.Claim(); !claimed {
			t.Fatal("a session at rest refuses a claim")
		}
		fx.send(t, message("taken"))
		if waiting := fx.backlog.Len(); waiting != 0 {
			t.Fatalf("%d messages wait, want the first one taken", waiting)
		}
		fx.send(t, message("first behind"))
		fx.send(t, message("second behind"))
		stop()
		if got := fx.abandoned(); !slices.Equal(got, []string{"taken", "first behind", "second behind"}) {
			t.Fatalf("abandoned %q, want the message taken then the ones that wait, in order", got)
		}
		if waiting := fx.backlog.Len(); waiting != 0 {
			t.Fatalf("%d messages still wait after the stop", waiting)
		}
		left := fx.leftTheQueue()
		if len(left) != 3 {
			t.Fatalf("%d messages left the queue, want 3: %v", len(left), left)
		}
		for id, ops := range left {
			if len(ops) != 1 {
				t.Fatalf("message %s left the queue through %q, want it told once", id, ops)
			}
		}
		fx.hearsNothing(t)
	})
}

func TestTurnsAreCountedByTheirEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("answered"))
		fx.say(reply("done"))
		fx.send(t, message("cut"))
		fx.hangUp()
		if *fx.counts != (tally{started: 2, completed: 1, abandoned: 1}) {
			t.Fatalf("counts = %+v, want two turns started, one completed, one abandoned", *fx.counts)
		}
	})
}

func TestAReplyIsShownBeforeTheTaskThatWaitsForItIsAnswered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		answered := make(chan string, 1)
		early := false
		fx.published = func(event contracts.Event) {
			if event.Body.Type() == contracts.EventReply {
				synctest.Wait()
				early = len(answered) != 0
			}
		}
		fx.start(t)
		go func() {
			text, err := fx.backlog.Ask(t.Context(), backlog.Seed{Task: "greet", TurnID: "turn-asked"})
			if err != nil {
				t.Errorf("the task failed: %v", err)
			}
			answered <- text
		}()
		synctest.Wait()
		fx.says <- reply("Hello.")
		if text := <-answered; text != "Hello." {
			t.Fatalf("answered %q, want the reply", text)
		}
		if early {
			t.Fatal("the task was answered before its reply was shown")
		}
	})
}
