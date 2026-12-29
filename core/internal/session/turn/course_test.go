package turn

import (
	"slices"
	"strconv"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/probewire"
)

func TestTheProjectAReplySettlesIsKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("where"))
		fx.say(reply("nowhere"))
		fx.send(t, message("where"))
		settled := reply("here")
		settled.Project = "game"
		fx.say(settled)
		if !slices.Equal(fx.projects, []string{"game"}) {
			t.Fatalf("projects = %q, want the settled one alone", fx.projects)
		}
	})
}

func TestTheAnswersToTheHostStayOutOfTheTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		history := contracts.Event{T: historywire.EventHistory, Who: "3", Text: `{"messages":[]}`, Done: true}
		sizes := probewire.Answer(probewire.Probe("c3"), contracts.Event{T: probewire.EventSizes})
		fx.say(history, sizes, reply("done"))
		if kept := len(fx.shown(history.T)) + len(fx.shown(sizes.T)); kept != 0 {
			t.Fatalf("%d answers to the host were shown", kept)
		}
		if shown := fx.shown(contracts.EventReply); len(shown) != 1 {
			t.Fatalf("replies shown = %+v, want the turn to go on to its reply", shown)
		}
	})
}

func TestANoticeOfTheAgentIsShownWithItsCode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		code := strconv.FormatUint(uint64(contracts.CodeResumeLost), 10)
		fx.say(contracts.Event{T: contracts.EventBackendNotice, Value: code})
		if shown := fx.shown(contracts.EventBackendNotice); len(shown) != 1 || shown[0].Value != code || shown[0].Text != "" {
			t.Fatalf("notices shown = %+v, want one that carries code %s and no text", shown, code)
		}
	})
}

func TestATurnThatCrossesItsCeilingIsInterruptedOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.allowance = Allowance{Headroom: 20, Capped: true}
		fx.start(t)
		fx.send(t, message("hello"))
		fx.hearing(t)
		fx.say(contracts.Event{Body: contracts.StatusTextEvent{Spend: contracts.Spend{TokensIn: 12}}})
		fx.hearsNothing(t)
		fx.say(contracts.Event{Body: contracts.StatusTextEvent{Spend: contracts.Spend{TokensIn: 60, Tokens: 20}}}, contracts.Event{Body: contracts.StatusTextEvent{Spend: contracts.Spend{TokensIn: 90}}})
		if stopped := fx.hearing(t); stopped.Body.Type() != contracts.EventInterrupt {
			t.Fatalf("the agent heard %+v, want an interruption", stopped)
		}
		fx.hearsNothing(t)
		var notices []contracts.Notice
		for _, event := range fx.shown(contracts.EventStatus) {
			if event.Notice != nil {
				notices = append(notices, *event.Notice)
			}
		}
		want := []contracts.Arg{contracts.Text("Spent", "80"), contracts.Text("Margin", "20")}
		if len(notices) != 1 || notices[0].Code != contracts.CodeTurnTokenCeiling || !slices.Equal(notices[0].Args, want) {
			t.Fatalf("notices = %+v, want the ceiling once with %+v", notices, want)
		}
	})
}

func TestAnAgentThatHangsUpAbandonsTheTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		fx.hangUp()
		if got := fx.abandoned(); len(got) != 1 {
			t.Fatalf("abandoned %q, want the turn once", got)
		}
		if len(fx.lines) != 2 || !fx.lines[1].Interrupted || fx.lines[1].TurnID != "turn-1" {
			t.Fatalf("lines = %+v, want the message then the interruption of turn-1", fx.lines)
		}
		if fx.Working() {
			t.Fatal("an abandoned turn still runs")
		}
	})
}

func TestAPickThatIsCutIsTracedOnceAndShownToNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, backlog.Item{Event: contracts.Event{Body: contracts.PickEvent{Choice: "yes"}}})
		fx.hangUp()
		if len(fx.traces) != 1 || !fx.traces[0].Abandoned {
			t.Fatalf("traces = %+v, want one abandoned turn", fx.traces)
		}
		if got := fx.abandoned(); len(got) != 0 {
			t.Fatalf("abandoned %q, want nothing shown for a pick", got)
		}
	})
}

func TestATurnThatSpendsTheRestTellsThatTheSessionIsPaused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("hello"))
		fx.allowance = Allowance{Reason: pause.Cost}
		fx.say(reply("done"))
		if shown := fx.shown(contracts.EventPaused); len(shown) != 1 || shown[0].Text != pause.Cost.String() {
			t.Fatalf("pauses shown = %+v, want one for %s", shown, pause.Cost)
		}
	})
}
