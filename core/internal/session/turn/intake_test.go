package turn

import (
	"slices"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

func TestASubmittedMessageReachesTheAgentWithItsAuthorAndItsFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		inbound := contracts.Inbound{
			Conversation: contracts.Conversation{Gateway: "oak", ID: "room"}, MessageID: "m1",
			Author: "alice", AuthorID: "u1", Text: "look",
			Attachments: []contracts.Attachment{{Filename: "a.png"}},
		}
		if err := fx.Submit(t.Context(), inbound, exchange.Exchange{}, nil); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		asked := fx.hearing(t)
		if asked.Who != "alice" || asked.Origin != "oak" || asked.Text != "look" || !slices.Equal(asked.Attachments, []string{"/tmp/a.png"}) {
			t.Fatalf("the agent heard %+v, want the message of alice with its file", asked)
		}
		if len(fx.resolved) != 1 || fx.resolved[0].ID != "m1" || fx.resolved[0].AuthorID != "u1" {
			t.Fatalf("resolved %+v, want the message that carries the file", fx.resolved)
		}
	})
}

func TestAMessageShowsItsGatewayAuthorOrTheSessionThatSentIt(t *testing.T) {
	for name, test := range map[string]struct {
		authorID, from       string
		wantAuthor, wantFrom string
	}{
		"a person on a gateway": {authorID: "42", wantAuthor: "42"},
		"a person on this host": {authorID: authz.LocalPersonID},
		"another session":       {authorID: "42", from: "lead", wantFrom: "lead"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fx := newFixture()
				fx.start(t)
				inbound := contracts.Inbound{Author: "tester", AuthorID: test.authorID, Text: "hello"}
				if err := fx.Submit(t.Context(), inbound, exchange.Exchange{From: test.from, Genre: exchange.Message}, nil); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				if asked := fx.hearing(t); asked.AuthorID != test.wantAuthor || asked.From != test.wantFrom {
					t.Fatalf("the agent heard author %q from %q, want author %q from %q", asked.AuthorID, asked.From, test.wantAuthor, test.wantFrom)
				}
				shown := fx.shown(eventwire.EventHuman)
				if len(shown) != 1 || shown[0].Who != "tester" || shown[0].AuthorID != test.wantAuthor || shown[0].From != test.wantFrom {
					t.Fatalf("messages published = %+v, want one with author %q from %q", shown, test.wantAuthor, test.wantFrom)
				}
			})
		})
	}
}

func TestAMessageWithoutFilesResolvesNone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		if err := fx.Submit(t.Context(), contracts.Inbound{Author: "alice", Text: "look"}, exchange.Exchange{}, nil); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if asked := fx.hearing(t); asked.Attachments != nil || len(fx.resolved) != 0 {
			t.Fatalf("files %q resolved from %+v, want none", asked.Attachments, fx.resolved)
		}
	})
}

func TestAChoiceReachesTheAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		if err := fx.Pick("2"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if asked := fx.hearing(t); asked.T != eventwire.EventPick || asked.Value != "2" {
			t.Fatalf("the agent heard %+v, want the choice", asked)
		}
	})
}

func TestOnlyARefusedSeedIsAnnounced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		for range testCapacity {
			if err := fx.Seed("waiting", backlog.Handoff{}); err != nil {
				t.Fatal(err)
			}
		}
		if err := fx.Offer("offered", backlog.Handoff{}); err == nil {
			t.Fatal("a full session took an offered task")
		}
		if got := fx.abandoned(); len(got) != 0 {
			t.Fatalf("abandoned %q, want an offered task refused in silence", got)
		}
		if err := fx.Seed("seeded", backlog.Handoff{}); err == nil {
			t.Fatal("a full session took a seeded task")
		}
		fx.Refuse("refused", backlog.Handoff{})
		if got := fx.abandoned(); !slices.Equal(got, []string{"seeded", "refused"}) {
			t.Fatalf("abandoned %q, want the tasks refused aloud", got)
		}
	})
}

func TestAnInterruptionStopsTheRunningTurnAndLeavesTheMessageBehindIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.start(t)
		fx.send(t, message("running"))
		fx.send(t, message("behind"))
		fx.hearing(t)
		fx.Interrupt()
		synctest.Wait()
		if stopped := fx.hearing(t); stopped.T != eventwire.EventInterrupt {
			t.Fatalf("the agent heard %+v, want an interruption", stopped)
		}
		fx.say(contracts.Event{T: eventwire.EventReply, Done: true, Outcome: contracts.TurnInterrupted})
		if next := fx.hearing(t); next.Text != "behind" {
			t.Fatalf("the agent heard %+v, want the message behind the turn", next)
		}
	})
}

func TestAnInterruptionDuringACompactionGivesUpTheMessagesBehindIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture()
		fx.compacting = fx.Interrupt
		fx.send(t, backlog.Item{Event: contracts.Event{T: eventwire.EventCompactNow}})
		fx.send(t, message("behind"))
		fx.start(t)
		if stopped := fx.hearing(t); stopped.T != eventwire.EventInterrupt {
			t.Fatalf("the agent heard %+v, want an interruption", stopped)
		}
		fx.hearsNothing(t)
		if got := fx.abandoned(); !slices.Equal(got, []string{"behind"}) {
			t.Fatalf("abandoned %q, want the message behind the compaction", got)
		}
	})
}
