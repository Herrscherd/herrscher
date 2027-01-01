package voice

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestShowPublishesEachEventOnceAndShowsItToEachFollower(t *testing.T) {
	first, second := &screen{kind: "oak"}, &screen{kind: "cedar"}
	voice := voiceTo(t, first, second)

	voice.Show(t.Context(), contracts.Event{Body: contracts.ThinkingEvent{Text: "hmm"}})
	voice.Show(t.Context(), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})

	want := []contracts.EventType{contracts.EventThinking, contracts.EventReply}
	for name, got := range map[string][]contracts.Event{"publication": voice.published, "first": first.events, "second": second.events} {
		if !slices.Equal(typesOf(got), want) {
			t.Fatalf("%s got %v, want %v", name, typesOf(got), want)
		}
	}
}

func TestShowSignsWhatItPublishesAndShows(t *testing.T) {
	chatGateway := &screen{kind: "oak"}
	voice := voiceTo(t, chatGateway)
	voice.needs.Signature.Open(testTurn)

	voice.Show(t.Context(), contracts.Event{TurnID: "forged", Agent: "forged", Body: contracts.ReplyEvent{Text: "half"}})

	for name, got := range map[string][]contracts.Event{"publication": voice.published, "gateway": chatGateway.events} {
		if len(got) != 1 || got[0].TurnID != testTurn || got[0].Agent != "agent-1" || got[0].SessionIncarnation != "run-1" {
			t.Fatalf("%s got %+v, want one event signed by the session", name, got)
		}
	}
}

func TestPublishShowsNothingInTheConversations(t *testing.T) {
	chatGateway := &screen{kind: "oak"}
	voice := voiceTo(t, chatGateway)

	voice.Publish(contracts.Event{Body: contracts.StatusTextEvent{Text: "for the tabs"}})

	if len(voice.published) != 1 || len(chatGateway.events) != 0 {
		t.Fatalf("published %d and showed %d, want one published only", len(voice.published), len(chatGateway.events))
	}
}

func TestAnAnswerToSomeoneElsewhereIsPublishedOnly(t *testing.T) {
	chatGateway := &screen{kind: "oak"}
	voice := voiceTo(t, chatGateway)

	voice.Answer(fromElsewhere())
	voice.Show(t.Context(), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})

	if !voice.Elsewhere() || len(voice.published) != 1 || len(chatGateway.events) != 0 {
		t.Fatalf("elsewhere %v, published %d, showed %d, want one published only", voice.Elsewhere(), len(voice.published), len(chatGateway.events))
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
		gateways: []gateway.Gateway{held, open},
		levels:   map[string]string{"oak": audience.LevelAgreements},
		root:     t.TempDir(),
	})

	for _, event := range []contracts.Event{
		{Body: contracts.ThinkingEvent{Text: "hmm"}},
		{Body: contracts.ReplyEvent{Text: "done"}},
	} {
		voice.Show(t.Context(), event)
	}

	if len(held.events) != 1 || eventview.Of(held.events[0]).Text != "done" {
		t.Fatalf("the follower held to agreements got %+v, want the last reply only", held.events)
	}
	if len(open.events) != 2 {
		t.Fatalf("the other follower got %d events, want both", len(open.events))
	}
}

func TestQuietHoursHoldTheWordsOfTheHost(t *testing.T) {
	chatGateway := &screen{kind: "oak"}
	voice := quietVoiceTo(t, chatGateway)

	voice.Say(t.Context(), contracts.Event{Body: contracts.StatusTextEvent{Text: "budget reached"}})
	voice.ShowNotice(t.Context(), accountNotice())

	if len(chatGateway.events) != 0 {
		t.Fatalf("the gateway got %+v during the quiet hours, want nothing", chatGateway.events)
	}
	if len(voice.published) != 2 {
		t.Fatalf("published %d events, want both: a publication is never held", len(voice.published))
	}
}

func TestQuietHoursLetTheAgentAndASignInThrough(t *testing.T) {
	chatGateway := &screen{kind: "oak"}
	voice := quietVoiceTo(t, chatGateway)

	voice.Show(t.Context(), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	voice.ShowNotice(t.Context(), contracts.Notice{Code: contracts.CodeMCPSignInRequired})

	if want := []contracts.EventType{contracts.EventReply, contracts.EventStatus}; !slices.Equal(typesOf(chatGateway.events), want) {
		t.Fatalf("the gateway got %v during the quiet hours, want %v", typesOf(chatGateway.events), want)
	}
}

func TestOutsideTheQuietHoursTheWordsOfTheHostAreShown(t *testing.T) {
	chatGateway := &screen{kind: "oak"}
	voice := voiceTo(t, chatGateway)

	voice.Say(t.Context(), contracts.Event{Body: contracts.StatusTextEvent{Text: "budget reached"}})

	if len(chatGateway.events) != 1 || eventview.Of(chatGateway.events[0]).Text != "budget reached" {
		t.Fatalf("the gateway got %+v, want the status of the host", chatGateway.events)
	}
}

func TestANoticeOfTheAgentIsDeliveredAndPublished(t *testing.T) {
	chatGateway := newNoticeScreen()
	voice := voiceTo(t, chatGateway)
	voice.needs.Delivery.Start(t.Context())
	event := contracts.Event{Body: contracts.BackendNoticeEvent{Code: int(contracts.CodeResumeLost)}}

	voice.NotifyFromAgent(t.Context(), event)

	if notice := awaitNotified(t, chatGateway); notice.Code != contracts.CodeResumeLost {
		t.Fatalf("delivered %+v, want the code of the agent", notice)
	}
	if len(voice.published) != 1 || voice.published[0].Body != event.Body {
		t.Fatalf("published %+v, want the event of the agent", voice.published)
	}
}

func TestANoticeOfTheAgentWithoutACodeIsDropped(t *testing.T) {
	for _, code := range []int{65536, -1} {
		voice := voiceTo(t, newNoticeScreen())
		voice.NotifyFromAgent(t.Context(), contracts.Event{Body: contracts.BackendNoticeEvent{Code: code}})
		if len(voice.published) != 0 {
			t.Fatalf("a notice of code %d was published: %+v", code, voice.published)
		}
	}
}

func TestATokenCeilingFollowsTheTurnRouteOfEachGateway(t *testing.T) {
	cut, kept := &screen{kind: "oak"}, &screen{kind: "cedar"}
	voice := voiceIn(t, setting{gateways: []gateway.Gateway{cut, kept}, routes: noticeroute.Policy{}.With(noticeroute.Turn, "oak", false), root: t.TempDir()})

	voice.ShowNotice(t.Context(), contracts.Notice{Code: contracts.CodeTurnTokenCeiling})

	if len(cut.events) != 0 || len(kept.events) != 1 || len(voice.published) != 1 {
		t.Fatalf("cut gateway got %d, kept got %d, published %d, want 0, 1 and 1", len(cut.events), len(kept.events), len(voice.published))
	}
}

func TestAnAnswerFromAnUnfollowedGatewayLeavesTheOriginUnknown(t *testing.T) {
	voice := voiceTo(t, &screen{kind: "oak"})
	voice.Answer(fromElsewhere())
	if got := voice.Origin(); got.Known {
		t.Fatalf("origin %+v of an answer from a gateway not followed, want unknown so that every gateway asks", got)
	}
}

func TestAnAnswerFromAFollowerIsKnownToItsSurface(t *testing.T) {
	voice := voiceTo(t, &screen{kind: "oak"})
	voice.Answer(contracts.Conversation{Gateway: "oak"})
	if got := voice.Origin(); got != (noticeroute.Origin{Surface: "oak", Known: true}) {
		t.Fatalf("origin %+v, want the surface oak", got)
	}
}

func TestAnAnswerFromTheAppIsKnownToNoGateway(t *testing.T) {
	voice := voiceTo(t, &screen{kind: "oak"})
	voice.Answer(contracts.Conversation{})
	if got := voice.Origin(); got != (noticeroute.Origin{Known: true}) {
		t.Fatalf("origin %+v, want known with no surface", got)
	}
}

func TestAnUnansweredTurnIsKnownToNoSurface(t *testing.T) {
	voice := voiceTo(t, &screen{kind: "oak"})
	voice.Answer(contracts.Conversation{Gateway: "oak"})
	voice.Unanswered()
	if got := voice.Origin(); got.Known {
		t.Fatalf("origin %+v of an unanswered turn, want unknown", got)
	}
}
