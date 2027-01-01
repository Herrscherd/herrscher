package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type relayFixture struct {
	table  *sessionTable
	routed mention.Resolver
	lead   *live.Session
	worker *live.Session
	sent   []recordedSend
	events []contracts.Event
}

func newRelayFixture(t *testing.T, extra ...state.Session) *relayFixture {
	t.Helper()
	return newRelayFixtureOver(t, mentionState(t, extra...))
}

func newRelayFixtureOver(t *testing.T, st *state.State) *relayFixture {
	t.Helper()
	return newConfiguredRelayFixture(t, st, func(_, _ *driverNeeds) {})
}

func newConfiguredRelayFixture(t *testing.T, st *state.State, configure func(lead, worker *driverNeeds)) *relayFixture {
	t.Helper()
	fx := &relayFixture{}
	h := mentionHub(t, st, &fx.sent)
	fx.table = newSessionTable(tableNeeds{messages: clitext.NewMessages(), language: fixedLanguageSource(i18n.English)})
	fx.routed = h.mentions.route
	lead := driverNeeds{name: "lead", publish: func(event contracts.Event) { fx.events = append(fx.events, event) }, relay: fx.table.relayFrom("lead", fx.routed, letIn), cursors: st}
	worker := driverNeeds{name: "worker", relay: fx.table.relayFrom("worker", fx.routed, letIn)}
	configure(&lead, &worker)
	fx.lead, fx.worker = testDriver(lead), testDriver(worker)
	fx.table.register(fx.lead)
	fx.table.register(fx.worker)
	return fx
}

func (fx *relayFixture) fromLead(t *testing.T, inbound gateway.Inbound) (string, bool, error) {
	t.Helper()
	return fx.table.relayFrom("lead", fx.routed, letIn)(t.Context(), inbound)
}

func (fx *relayFixture) editQueued(t *testing.T, id, text string) error {
	t.Helper()
	_, err := runRoutedQueue(contracts.WithPrincipal(t.Context(), "chat:1"), t, fx.table, fx.routed, "edit", "--name", "lead", "--id", id, "--text", text)
	return err
}

func (fx *relayFixture) staysWithLead(t *testing.T, inbound gateway.Inbound) {
	t.Helper()
	child, relayed, err := fx.fromLead(t, inbound)
	if err != nil || relayed {
		t.Fatalf("the message went to %q (relayed %t, err %v), want it left to the parent", child, relayed, err)
	}
	if got := queuedTexts(fx.worker); len(got) != 0 {
		t.Fatalf("the child received %v, want nothing", got)
	}
}

func polledMessage(kind, author, content string) gateway.Inbound {
	return gateway.Inbound{MessageID: "m1", AuthorID: author, Author: "shan", Text: content, Conversation: contracts.Conversation{Gateway: kind}}
}

func queuedTexts(d *live.Session) []string {
	var texts []string
	entries := d.Backlog.Waiting()
	for index := range entries {
		texts = append(texts, entries[index].Text)
	}
	return texts
}

func TestAPolledHumanMessageAddressedToAChildReachesThatChild(t *testing.T) {
	fx := newRelayFixture(t)
	child, relayed, err := fx.fromLead(t, polledMessage("chat", "1", "@reviewer relis le diff"))
	if err != nil || !relayed || child != "worker" {
		t.Fatalf("the message went to %q (relayed %t, err %v), want worker", child, relayed, err)
	}
	if got := queuedTexts(fx.worker); len(got) != 1 || got[0] != "relis le diff" {
		t.Fatalf("worker queue = %v, want the text after the name", got)
	}
}

func TestTheChannelOfAPolledMessageLearnsWhichChildTookIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		room := &sinkRecorder{}
		st := authzState(t, []state.Session{{Name: "lead"}, {Name: "worker", Parent: "lead", Agent: "reviewer"}}, map[string]string{"rec:1": "operator"})
		fx := newConfiguredRelayFixture(t, st, func(lead, _ *driverNeeds) {
			lead.channel, lead.following = "room", followedBy(plugin.GatewaySet{Gateway: room, Reader: room})
			lead.link = newStandInAgent().link()
		})
		startDriver(t.Context(), t, fx.lead)
		synctest.Wait()
		room.feedFrom("@reviewer relis le diff", "1")
		time.Sleep(time.Minute)
		requireSettled(t, func() bool { return len(queuedTexts(fx.worker)) == 1 }, "the child gets the message")
		requireSettled(t, func() bool { return room.toldAbout("worker") }, "the channel learns which child took it")
	})
}

func TestAnAmbiguousPolledAtNameIsRefusedWithoutFallback(t *testing.T) {
	fx := newRelayFixture(t, state.Session{Name: "other", Parent: "lead", Agent: "reviewer"})
	_, relayed, err := fx.fromLead(t, polledMessage("chat", "1", "@reviewer relis"))
	if err == nil || relayed {
		t.Fatalf("relayed %t, err %v, want the ambiguous name refused", relayed, err)
	}
	if said := errortext.Localize(clitext.NewMessages(), i18n.English, err).Error(); !strings.Contains(said, "worker") || !strings.Contains(said, "other") {
		t.Fatalf("the refusal must name both children: %s", said)
	}
	if len(queuedTexts(fx.worker)) != 0 || len(fx.sent) != 0 {
		t.Fatalf("an ambiguous polled @name reached a session: worker=%v sent=%v", queuedTexts(fx.worker), fx.sent)
	}
}

func TestAPolledSenderWhoSeesTheChildButMayNotWriteToItIsRefusedWithoutFallback(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "lead", Agent: "codeur"},
		{Name: "worker", Parent: "lead", Agent: "reviewer"},
	}, map[string]string{"chat:2": "viewer"})
	fx := newRelayFixtureOver(t, st)
	_, relayed, err := fx.fromLead(t, polledMessage("chat", "2", "@reviewer relis"))
	if err == nil || relayed {
		t.Fatalf("relayed %t, err %v, want a sender who may not write refused", relayed, err)
	}
	if len(queuedTexts(fx.worker)) != 0 {
		t.Fatalf("a refused polled message was delivered: %v", queuedTexts(fx.worker))
	}
}

func TestAPolledSenderWhoCannotSeeTheChildKeepsTheMessageWithTheParent(t *testing.T) {
	fx := newRelayFixture(t)
	fx.staysWithLead(t, polledMessage("chat", "9", "@reviewer relis"))
}

func TestAnAgentMessageOnAPolledChannelIsNeverRoutedByAnAtName(t *testing.T) {
	fx := newRelayFixture(t)
	fx.staysWithLead(t, polledMessage("", "1", "@reviewer relis"))
}

func TestAQueuedMessageEditedWithAnAtNameMovesToThatChild(t *testing.T) {
	fx := newRelayFixture(t)
	if err := fx.lead.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "brouillon"}}}); err != nil {
		t.Fatal(err)
	}
	id := fx.lead.Backlog.Waiting()[0].ID
	if err := fx.editQueued(t, id, "@reviewer relis le diff"); err != nil {
		t.Fatal(err)
	}
	if got := queuedTexts(fx.worker); len(got) != 1 || got[0] != "relis le diff" {
		t.Fatalf("worker queue = %v, want the edited message", got)
	}
	if got := queuedTexts(fx.lead); len(got) != 0 {
		t.Fatalf("the parent still holds the moved message: %v", got)
	}
	if !slices.ContainsFunc(fx.events, func(event contracts.Event) bool {
		queued, ok := event.Body.(contracts.QueueEvent)
		return ok && queued.MessageID == id && queued.Op == contracts.QueueDropped
	}) {
		t.Fatalf("the parent never announced that %s left its queue: %+v", id, fx.events)
	}
}

func TestAQueuedMessageWithAFileMovesToTheChildNamedAlone(t *testing.T) {
	fx := newRelayFixture(t)
	if err := fx.lead.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "brouillon", Attachments: []string{"plan.png"}}}}); err != nil {
		t.Fatal(err)
	}
	id := fx.lead.Backlog.Waiting()[0].ID
	if err := fx.editQueued(t, id, "@reviewer"); err != nil {
		t.Fatal(err)
	}
	moved := fx.worker.Backlog.Waiting()
	if len(moved) != 1 || moved[0].Text != "" || moved[0].Attachments != 1 {
		t.Fatalf("worker queue = %+v, want the file moved with an empty text", moved)
	}
}

func TestAQueuedMessageRefusedByItsChildStaysAtItsPlaceInTheParent(t *testing.T) {
	fx := newConfiguredRelayFixture(t, mentionState(t), func(_, worker *driverNeeds) {
		worker.queueCapacity, worker.enqueueTimeout = 1, time.Millisecond
	})
	for _, text := range []string{"premier", "second", "troisième"} {
		if err := fx.lead.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: text}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.worker.Backlog.Send(backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Text: "occupé"}}}); err != nil {
		t.Fatal(err)
	}
	before := fx.lead.Backlog.Waiting()
	if err := fx.editQueued(t, before[1].ID, "@reviewer relis"); err == nil {
		t.Fatal("a full child accepted the moved message")
	}
	after := fx.lead.Backlog.Waiting()
	if len(after) != len(before) {
		t.Fatalf("parent queue = %v, want the three messages kept", queuedTexts(fx.lead))
	}
	for idx := range before {
		if after[idx].ID != before[idx].ID || after[idx].Text != before[idx].Text {
			t.Fatalf("parent queue = %v, want the messages in their order with their ids", queuedTexts(fx.lead))
		}
	}
}

func (s *sinkRecorder) toldAbout(word string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.emitted, func(event contracts.Event) bool {
		return event.Body.Type() == contracts.EventStatus && strings.Contains(eventview.Of(event).Text, word)
	})
}

func letIn(context.Context, string, string) error { return nil }

func TestABotThatStaysSilentOnTheParentRelaysNothing(t *testing.T) {
	fx := newRelayFixture(t)
	silent := fx.table.relayFrom("lead", fx.routed, func(context.Context, string, string) error { return gateway.ErrStaySilent })
	child, relayed, err := silent(t.Context(), polledMessage("chat", "1", "@reviewer relis"))
	if !errors.Is(err, gateway.ErrStaySilent) || relayed || child != "" {
		t.Fatalf("the message went to %q (relayed %t, err %v), want silence", child, relayed, err)
	}
	if len(queuedTexts(fx.worker)) != 0 || len(fx.sent) != 0 {
		t.Fatalf("a silenced message reached a session: worker=%v sent=%v", queuedTexts(fx.worker), fx.sent)
	}
}

func TestABotThatStaysSilentOnTheRoutedChildRelaysNothingToIt(t *testing.T) {
	fx := newRelayFixture(t)
	silentOnWorker := fx.table.relayFrom("lead", fx.routed, func(_ context.Context, session, _ string) error {
		if session == "worker" {
			return gateway.ErrStaySilent
		}
		return nil
	})
	_, relayed, err := silentOnWorker(t.Context(), polledMessage("chat", "1", "@reviewer relis"))
	if !errors.Is(err, gateway.ErrStaySilent) || relayed {
		t.Fatalf("relayed %t, err %v, want silence toward worker", relayed, err)
	}
	if len(queuedTexts(fx.worker)) != 0 {
		t.Fatalf("a silenced child took the message: %v", queuedTexts(fx.worker))
	}
}
