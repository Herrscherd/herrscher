package turn

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestASessionThatLostItsAccessTakesNoMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.left = true
		fx.start(t)
		fx.send(t, message("refused"))
		fx.hearsNothing(t)
		if got := fx.abandoned(); !slices.Equal(got, []string{"refused"}) {
			t.Fatalf("abandoned %q, want the refused message", got)
		}
		if shown := fx.shown(contracts.EventStatus); len(shown) != 1 || !strings.Contains(textOf(shown[0]), testSession) {
			t.Fatalf("status shown = %+v, want one that names the session", shown)
		}
	})
}

func TestASessionOutOfAllowanceSaysWhyAndTakesNoMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.allowance = Allowance{Reason: pause.Cost}
		fx.start(t)
		fx.send(t, message("refused"))
		fx.hearsNothing(t)
		if shown := fx.shown(contracts.EventPaused); len(shown) != 1 || pausedReasonOf(shown[0]) != pause.Cost.String() {
			t.Fatalf("pauses shown = %+v, want one for %s", shown, pause.Cost)
		}
		if _, open := fx.StartedAt(); open {
			t.Fatal("a refused message opened a turn")
		}
	})
}

func TestAMessageWaitsForTheSignInsAndIsGivenUpAtTheirLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.unsigned = true
		fx.start(t)
		fx.send(t, message("held"))
		if got := fx.abandoned(); len(got) != 0 {
			t.Fatalf("abandoned %q before the limit", got)
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		fx.hearsNothing(t)
		if got := fx.abandoned(); !slices.Equal(got, []string{"held"}) {
			t.Fatalf("abandoned %q, want the message held too long", got)
		}
		if _, open := fx.StartedAt(); open {
			t.Fatal("a turn was opened behind the sign in")
		}
	})
}

func TestAnInterruptionGivesUpTheMessageHeldByASignIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.unsigned = true
		fx.start(t)
		fx.send(t, message("held"))
		fx.Interrupt()
		synctest.Wait()
		if got := fx.abandoned(); !slices.Equal(got, []string{"held"}) {
			t.Fatalf("abandoned %q, want the message the sign in held", got)
		}
	})
}

func TestAPickGoesOutAsAFreshTurnWithoutTheMarksItCameWith(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, backlog.Item{Event: contracts.Event{TurnID: "turn-of-another", SessionIncarnation: "other", Agent: "other", Body: contracts.PickEvent{Choice: "yes"}}})
		pick := fx.hearing(t)
		if bodyAs[contracts.PickEvent](pick).Choice != "yes" || pick.TurnID != "turn-1" || pick.SessionIncarnation != "" || pick.Agent != "" {
			t.Fatalf("the agent heard %+v, want the pick as turn-1 and no other mark", pick)
		}
	})
}

func TestTheMessageOfAnotherSessionIsKeptFromTheGateways(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		brief := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
		if err := fx.Seed("find the bug", brief); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if shown := fx.shown(contracts.EventHuman); len(shown) != 1 || textOf(shown[0]) != "find the bug" || !bodyAs[contracts.HumanEvent](shown[0]).Delegated || bodyAs[contracts.HumanEvent](shown[0]).From != "lead" {
			t.Fatalf("messages published = %+v, want the brief of lead", shown)
		}
		if shown := fx.screen.of(contracts.EventHuman); len(shown) != 0 {
			t.Fatalf("the gateway received %+v, want nothing of an exchange between sessions", shown)
		}
		fx.say(reply("found"))
		fx.send(t, message("thanks"))
		if shown := fx.screen.of(contracts.EventHuman); len(shown) != 1 || textOf(shown[0]) != "thanks" {
			t.Fatalf("the gateway received %+v, want the message of a person", shown)
		}
	})
}

func pausedReasonOf(event contracts.Event) string {
	paused := eventview.BodyAs[contracts.PausedEvent](event.Body)
	return paused.Reason
}

func TestAHandedOverTaskLeavesTheAnswerWithoutAnOrigin(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		fx.say(reply("hi"))
		if !fx.spoken.Origin().Known {
			t.Fatal("the answer to a person is unknown to the notice routes")
		}
		brief := backlog.Handoff{Delegated: true, Exchange: exchange.Exchange{From: "lead", Genre: exchange.Brief}}
		if err := fx.Seed("find the bug", brief); err != nil {
			t.Fatal(err)
		}
		fx.say(reply("found"))
		if fx.spoken.Origin().Known {
			t.Fatal("a task handed over by a session kept the origin of the last person")
		}
	})
}
