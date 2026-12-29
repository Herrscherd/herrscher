package voice

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"slices"
	"strconv"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func TestShowPublishesEachEventOnceAndShowsItToEachFollower(t *testing.T) {
	first, second := &screen{kind: "oak"}, &screen{kind: "cedar"}
	voice := voiceTo(t, first, second)

	voice.Show(t.Context(), contracts.Event{Body: contracts.ThinkingEvent{Text: "hmm"}})
	voice.Show(t.Context(), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})

	want := []string{contracts.EventThinking, contracts.EventReply}
	for name, got := range map[string][]contracts.Event{"publication": voice.published, "first": first.events, "second": second.events} {
		if !slices.Equal(typesOf(got), want) {
			t.Fatalf("%s got %v, want %v", name, typesOf(got), want)
		}
	}
}

func TestShowSignsWhatItPublishesAndShows(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := voiceTo(t, gateway)
	voice.needs.Signature.Open(testTurn)

	voice.Show(t.Context(), contracts.Event{TurnID: "forged", Agent: "forged", Body: contracts.ReplyEvent{Text: "half"}})

	for name, got := range map[string][]contracts.Event{"publication": voice.published, "gateway": gateway.events} {
		if len(got) != 1 || got[0].TurnID != testTurn || got[0].Agent != "agent-1" || got[0].SessionIncarnation != "run-1" {
			t.Fatalf("%s got %+v, want one event signed by the session", name, got)
		}
	}
}

func TestPublishShowsNothingInTheConversations(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := voiceTo(t, gateway)

	voice.Publish(contracts.Event{Body: contracts.StatusTextEvent{Text: "for the tabs"}})

	if len(voice.published) != 1 || len(gateway.events) != 0 {
		t.Fatalf("published %d and showed %d, want one published only", len(voice.published), len(gateway.events))
	}
}

func TestAnAnswerToSomeoneElsewhereIsPublishedOnly(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := voiceTo(t, gateway)

	voice.Answer(fromElsewhere())
	voice.Show(t.Context(), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})

	if !voice.Elsewhere() || len(voice.published) != 1 || len(gateway.events) != 0 {
		t.Fatalf("elsewhere %v, published %d, showed %d, want one published only", voice.Elsewhere(), len(voice.published), len(gateway.events))
	}
}

func TestAnAnswerToAFollowerOrToNobodyIsShown(t *testing.T) {
	voice := voiceTo(t, &screen{kind: "oak"})
	for _, origin := range []contracts.Conversation{{Gateway: "oak"}, {}} {
		voice.Answer(fromElsewhere())
		voice.Answer(origin)
		if voice.Elsewhere() {
			t.Fatalf("an answer to %+v is said elsewhere, want it shown to the followers", origin)
		}
	}
}

func TestAFollowerHeldToAgreementsGetsTheEndOfTheTurnOnly(t *testing.T) {
	held, open := &screen{kind: "oak"}, &screen{kind: "cedar"}
	voice := voiceIn(t, setting{
		gateways: []contracts.Gateway{held, open},
		levels:   map[string]string{"oak": audience.LevelAgreements},
		root:     t.TempDir(),
	})

	for _, event := range []contracts.Event{
		contracts.Event{Body: contracts.ThinkingEvent{Text: "hmm"}},
		contracts.Event{Body: contracts.ReplyEvent{Text: "half"}},
		contracts.Event{Body: contracts.ReplyEvent{Text: "done"}},
	} {
		voice.Show(t.Context(), event)
	}

	if len(held.events) != 1 || !eventview.Of(held.events[0]).Done {
		t.Fatalf("the follower held to agreements got %+v, want the last reply only", held.events)
	}
	if len(open.events) != 3 {
		t.Fatalf("the other follower got %d events, want all 3", len(open.events))
	}
}

func TestQuietHoursHoldTheWordsOfTheHost(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := quietVoiceTo(t, gateway)

	voice.Say(t.Context(), contracts.Event{Body: contracts.StatusTextEvent{Text: "budget reached"}})
	voice.ShowNotice(t.Context(), accountNotice())

	if len(gateway.events) != 0 {
		t.Fatalf("the gateway got %+v during the quiet hours, want nothing", gateway.events)
	}
	if len(voice.published) != 2 {
		t.Fatalf("published %d events, want both: a publication is never held", len(voice.published))
	}
}

func TestQuietHoursLetTheAgentAndASignInThrough(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := quietVoiceTo(t, gateway)

	voice.Show(t.Context(), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	voice.ShowNotice(t.Context(), contracts.Notice{Code: contracts.CodeMCPSignInRequired})

	if want := []string{contracts.EventReply, contracts.EventStatus}; !slices.Equal(typesOf(gateway.events), want) {
		t.Fatalf("the gateway got %v during the quiet hours, want %v", typesOf(gateway.events), want)
	}
}

func TestOutsideTheQuietHoursTheWordsOfTheHostAreShown(t *testing.T) {
	gateway := &screen{kind: "oak"}
	voice := voiceTo(t, gateway)

	voice.Say(t.Context(), contracts.Event{Body: contracts.StatusTextEvent{Text: "budget reached"}})

	if len(gateway.events) != 1 || eventview.Of(gateway.events[0]).Text != "budget reached" {
		t.Fatalf("the gateway got %+v, want the status of the host", gateway.events)
	}
}

func TestANoticeOfTheAgentIsDeliveredAndPublished(t *testing.T) {
	gateway := newNoticeScreen()
	voice := voiceTo(t, gateway)
	voice.needs.Delivery.Start(t.Context())
	event := contracts.Event{T: contracts.EventBackendNotice, Value: strconv.Itoa(int(contracts.CodeResumeLost))}

	voice.NotifyFromAgent(t.Context(), event)

	if notice := awaitNotified(t, gateway); notice.Code != contracts.CodeResumeLost {
		t.Fatalf("delivered %+v, want the code of the agent", notice)
	}
	if len(voice.published) != 1 || voice.published[0].Value != event.Value {
		t.Fatalf("published %+v, want the event of the agent", voice.published)
	}
}

func TestANoticeOfTheAgentWithoutACodeIsDropped(t *testing.T) {
	for _, value := range []string{"resume_lost", "65536", "-1", ""} {
		voice := voiceTo(t, newNoticeScreen())
		voice.NotifyFromAgent(t.Context(), contracts.Event{T: contracts.EventBackendNotice, Value: value})
		if len(voice.published) != 0 {
			t.Fatalf("a notice of code %q was published: %+v", value, voice.published)
		}
	}
}
