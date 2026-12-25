package host

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type relayFixture struct {
	table  *sessionTable
	lead   *sessionDriver
	worker *sessionDriver
	sent   []recordedSend
	events []contracts.Event
}

func newRelayFixture(t *testing.T, extra ...state.Session) *relayFixture {
	t.Helper()
	return newRelayFixtureOver(t, mentionState(t, extra...))
}

func newRelayFixtureOver(t *testing.T, st *state.State) *relayFixture {
	t.Helper()
	fx := &relayFixture{}
	h := mentionHub(t, st, &fx.sent)
	fx.table = newSessionTable(clitext.NewMessages(), fixedLanguageSource(i18n.English), nil)
	fx.table.routes = h.routeMention
	fx.lead = newSessionDriver(clitext.NewMessages(), "lead", nil, nil, nil, io.Discard)
	fx.lead.emitTap = func(event contracts.Event) { fx.events = append(fx.events, event) }
	fx.worker = newSessionDriver(clitext.NewMessages(), "worker", nil, nil, nil, io.Discard)
	fx.lead.sessions = fx.table
	fx.worker.sessions = fx.table
	fx.table.register("lead", fx.lead)
	fx.table.register("worker", fx.worker)
	return fx
}

func polledMessage(author, content string) contracts.Message {
	return contracts.Message{ID: "m1", AuthorID: author, AuthorName: "shan", Content: content}
}

func queuedTexts(d *sessionDriver) []string {
	var texts []string
	entries := d.queue.Messages()
	for index := range entries {
		texts = append(texts, entries[index].Item.ev.Text)
	}
	return texts
}

func TestAPolledHumanMessageAddressedToAChildReachesThatChild(t *testing.T) {
	fx := newRelayFixture(t)
	if _, ok := fx.lead.forwardPolled(context.Background(), []contracts.Message{polledMessage("1", "@reviewer relis le diff")}, "", contracts.Conversation{Gateway: "chat"}, &readledger.Ledger{}); !ok {
		t.Fatal("a routed polled message must not stop the reader")
	}
	if got := queuedTexts(fx.worker); len(got) != 1 || got[0] != "relis le diff" {
		t.Fatalf("worker queue = %v, want the text after the name", got)
	}
	if got := queuedTexts(fx.lead); len(got) != 0 {
		t.Fatalf("the parent received a routed message: %v", got)
	}
	if !hasStatusMentioning(fx.events, "worker") {
		t.Fatalf("the origin channel got no acknowledgement naming worker: %v", fx.events)
	}
}

func TestAnAmbiguousPolledAtNameIsRefusedWithoutFallback(t *testing.T) {
	fx := newRelayFixture(t, state.Session{Name: "other", Parent: "lead", Agent: "reviewer"})
	if _, ok := fx.lead.forwardPolled(context.Background(), []contracts.Message{polledMessage("1", "@reviewer relis")}, "", contracts.Conversation{Gateway: "chat"}, &readledger.Ledger{}); !ok {
		t.Fatal("a refused polled message must not stop the reader")
	}
	if len(queuedTexts(fx.worker)) != 0 || len(queuedTexts(fx.lead)) != 0 {
		t.Fatalf("an ambiguous polled @name queued messages: worker=%v lead=%v", queuedTexts(fx.worker), queuedTexts(fx.lead))
	}
	if len(fx.sent) != 0 {
		t.Fatalf("an ambiguous polled @name reached a session: %v", fx.sent)
	}
	if !hasStatusMentioning(fx.events, "worker") || !hasStatusMentioning(fx.events, "other") {
		t.Fatalf("the refusal must name both children: %v", fx.events)
	}
}

func TestAPolledSenderWhoSeesTheChildButMayNotWriteToItIsRefusedWithoutFallback(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "lead", Agent: "codeur"},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
	}, map[string]string{"chat:2": "viewer"})
	fx := newRelayFixtureOver(t, st)
	if _, ok := fx.lead.forwardPolled(context.Background(), []contracts.Message{polledMessage("2", "@reviewer relis")}, "", contracts.Conversation{Gateway: "chat"}, &readledger.Ledger{}); !ok {
		t.Fatal("a refused polled message must not stop the reader")
	}
	if len(queuedTexts(fx.worker)) != 0 || len(queuedTexts(fx.lead)) != 0 {
		t.Fatalf("a refused polled message was delivered: worker=%v lead=%v", queuedTexts(fx.worker), queuedTexts(fx.lead))
	}
	if len(fx.events) == 0 {
		t.Fatal("the origin channel was not told why the message was refused")
	}
}

func TestAPolledSenderWhoCannotSeeTheChildKeepsTheMessageWithTheParent(t *testing.T) {
	fx := newRelayFixture(t)
	if _, ok := fx.lead.forwardPolled(context.Background(), []contracts.Message{polledMessage("9", "@reviewer relis")}, "", contracts.Conversation{Gateway: "chat"}, &readledger.Ledger{}); !ok {
		t.Fatal("an unknown name must be forwarded")
	}
	if len(queuedTexts(fx.worker)) != 0 {
		t.Fatalf("a sender who cannot see the child reached it: %v", queuedTexts(fx.worker))
	}
	if got := queuedTexts(fx.lead); len(got) != 1 || got[0] != "@reviewer relis" {
		t.Fatalf("parent queue = %v, want the message unchanged", got)
	}
}

func TestAnAgentMessageOnAPolledChannelIsNeverRoutedByAnAtName(t *testing.T) {
	fx := newRelayFixture(t)
	if _, ok := fx.lead.forwardPolled(context.Background(), []contracts.Message{polledMessage("1", "@reviewer relis")}, "", contracts.Conversation{Gateway: ""}, &readledger.Ledger{}); !ok {
		t.Fatal("an unrouted polled message must be forwarded")
	}
	if len(queuedTexts(fx.worker)) != 0 {
		t.Fatalf("an agent message was routed to the child: %v", queuedTexts(fx.worker))
	}
	if got := queuedTexts(fx.lead); len(got) != 1 || got[0] != "@reviewer relis" {
		t.Fatalf("parent queue = %v, want the message kept whole", got)
	}
}

func TestABotAuthoredPolledMessageIsSkippedBeforeAnyRouting(t *testing.T) {
	fx := newRelayFixture(t)
	bot := polledMessage("1", "@reviewer relis")
	bot.AuthorBot = true
	fx.lead.forwardPolled(context.Background(), []contracts.Message{bot}, "", contracts.Conversation{Gateway: "chat"}, &readledger.Ledger{})
	if len(queuedTexts(fx.worker)) != 0 || len(queuedTexts(fx.lead)) != 0 {
		t.Fatalf("a bot message was delivered: worker=%v lead=%v", queuedTexts(fx.worker), queuedTexts(fx.lead))
	}
}

func TestAQueuedMessageEditedWithAnAtNameMovesToThatChild(t *testing.T) {
	fx := newRelayFixture(t)
	if err := fx.lead.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Text: "brouillon"}}); err != nil {
		t.Fatal(err)
	}
	id := fx.lead.queue.Messages()[0].ID
	family := queueFamily{sessions: fx.table}
	if err := family.moveToChild(context.Background(), fx.lead, id, "worker", "relis le diff"); err != nil {
		t.Fatal(err)
	}
	if got := queuedTexts(fx.worker); len(got) != 1 || got[0] != "relis le diff" {
		t.Fatalf("worker queue = %v, want the edited message", got)
	}
	if got := queuedTexts(fx.lead); len(got) != 0 {
		t.Fatalf("the parent still holds the moved message: %v", got)
	}
	if !slices.ContainsFunc(fx.events, func(event contracts.Event) bool {
		return event.Value == id && event.Queue != nil && event.Queue.Op == contracts.QueueDropped
	}) {
		t.Fatalf("the parent never announced that %s left its queue: %+v", id, fx.events)
	}
}

func TestAQueuedMessageWithAFileMovesToTheChildNamedAlone(t *testing.T) {
	st := mentionState(t)
	fx := newRelayFixtureOver(t, st)
	if err := fx.lead.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Text: "brouillon", Attachments: []string{"plan.png"}}}); err != nil {
		t.Fatal(err)
	}
	id := fx.lead.queue.Messages()[0].ID
	family := queueFamily{store: st, sessions: fx.table, messages: clitext.NewMessages(), lang: fixedLanguage(i18n.English)}
	input := contracts.Input{Args: map[string]string{paramName: "lead", paramQueueID: id, paramQueueText: "@reviewer"}}
	if _, err := family.editRun(contracts.WithPrincipal(context.Background(), "chat:1"), input); err != nil {
		t.Fatal(err)
	}
	moved := fx.worker.queue.Messages()
	if len(moved) != 1 || moved[0].Item.ev.Text != "" || !slices.Equal(moved[0].Item.ev.Attachments, []string{"plan.png"}) {
		t.Fatalf("worker queue = %+v, want the file moved with an empty text", moved)
	}
}

func TestAQueuedMessageRefusedByItsChildStaysAtItsPlaceInTheParent(t *testing.T) {
	fx := newRelayFixture(t)
	for _, text := range []string{"premier", "second", "troisième"} {
		if err := fx.lead.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Text: text}}); err != nil {
			t.Fatal(err)
		}
	}
	fx.worker.queue = testQueue(1)
	fx.worker.enqueueTimeout = time.Millisecond
	if err := fx.worker.enqueue(queued{ev: contracts.Event{T: eventwire.EventInput, Text: "occupé"}}); err != nil {
		t.Fatal(err)
	}
	before := fx.lead.queue.Messages()
	family := queueFamily{sessions: fx.table}
	if err := family.moveToChild(context.Background(), fx.lead, before[1].ID, "worker", "relis"); err == nil {
		t.Fatal("a full child accepted the moved message")
	}
	after := fx.lead.queue.Messages()
	if len(after) != len(before) {
		t.Fatalf("parent queue = %v, want the three messages kept", queuedTexts(fx.lead))
	}
	for idx := range before {
		if after[idx].ID != before[idx].ID || after[idx].Item.ev.Text != before[idx].Item.ev.Text {
			t.Fatalf("parent queue = %v, want the messages in their order with their ids", queuedTexts(fx.lead))
		}
	}
}

func hasStatusMentioning(events []contracts.Event, word string) bool {
	for index := range events {
		if events[index].T == eventwire.EventStatus && strings.Contains(events[index].Text, word) {
			return true
		}
	}
	return false
}
