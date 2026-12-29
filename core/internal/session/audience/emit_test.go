package audience

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAGatewayThatOnlyPostsReceivesFinalRepliesAlone(t *testing.T) {
	gateway := &postingGateway{kind: "chat"}
	audience := New("C0", Following{Gateways: []contracts.GatewaySet{{Gateway: gateway}}})
	for _, event := range []contracts.Event{
		contracts.Event{Body: contracts.HumanEvent{Who: "alice", Text: "hi"}},
		contracts.Event{Body: contracts.StatusTextEvent{Text: "Edit file.go"}},
		contracts.Event{Body: contracts.ChunkEvent{Text: "thinking"}},
		contracts.Event{Body: contracts.ResetEvent{}},
		contracts.Event{Body: contracts.ReplyEvent{}},
		contracts.Event{Body: contracts.ReplyEvent{Text: "Pick:\n1) yes\n2) no"}},
	} {
		audience.Emit(t.Context(), onlyRoom(audience), event)
	}
	if want := []string{"Pick:\n1) yes\n2) no"}; !slices.Equal(gateway.posted, want) {
		t.Fatalf("posted %q, want %q", gateway.posted, want)
	}
	if want := []contracts.Conversation{{Gateway: "chat", ID: "C0"}}; !slices.Equal(gateway.places, want) {
		t.Fatalf("posted in %+v, want %+v", gateway.places, want)
	}
}

func TestALongReplyIsPostedInSeveralMessages(t *testing.T) {
	gateway := &postingGateway{kind: "chat"}
	audience := New("", Following{Gateways: []contracts.GatewaySet{{Gateway: gateway}}})
	audience.Emit(t.Context(), onlyRoom(audience), contracts.Event{Body: contracts.ReplyEvent{Text: strings.Repeat("x", postLimit+50)}})
	if len(gateway.posted) != 2 {
		t.Fatalf("posted %d messages, want 2", len(gateway.posted))
	}
}

func TestAnEventGoesThroughTheRichestSinkOfTheGateway(t *testing.T) {
	sink := &sinkGateway{postingGateway: postingGateway{kind: "sink"}}
	routed := &routedGateway{postingGateway: postingGateway{kind: "routed"}}
	audience := New("C0", Following{Gateways: []contracts.GatewaySet{{Gateway: sink}, {Gateway: routed}}})
	for _, room := range audience.Rooms(Stream) {
		audience.Emit(t.Context(), room, contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	}
	if len(sink.emitted) != 1 || len(sink.posted) != 0 {
		t.Fatalf("the event sink received %d events and %d posts, want the event alone", len(sink.emitted), len(sink.posted))
	}
	if want := []contracts.Conversation{{Gateway: "routed", ID: "C0"}}; !slices.Equal(routed.routed, want) || len(routed.posted) != 0 {
		t.Fatalf("the routed sink received %+v and %d posts, want %+v alone", routed.routed, len(routed.posted), want)
	}
}

func TestNothingIsShownToAReleasedGatewayUntilItFollowsAgain(t *testing.T) {
	sink := &sinkGateway{postingGateway: postingGateway{kind: "chat"}}
	following := Following{Gateways: []contracts.GatewaySet{{Gateway: sink}}}
	audience := New("", following)
	room := onlyRoom(audience)

	audience.Bind(Following{})
	if audience.Emit(t.Context(), room, contracts.Event{Body: contracts.ChunkEvent{Text: "lost"}}) || len(sink.emitted) != 0 {
		t.Fatalf("a released gateway received %d events, want a refusal and none", len(sink.emitted))
	}
	audience.Bind(following)
	if !audience.Emit(t.Context(), room, contracts.Event{Body: contracts.ChunkEvent{Text: "seen"}}) || len(sink.emitted) != 1 {
		t.Fatalf("a gateway followed again received %d events, want 1", len(sink.emitted))
	}
}

func TestAnEventForAFollowerWithoutAGatewayIsNotRefused(t *testing.T) {
	audience := New("", Following{Gateways: []contracts.GatewaySet{{Reader: &homeReader{}}}})
	if !audience.Emit(t.Context(), onlyRoom(audience), contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}) {
		t.Fatal("an event for a follower without a gateway is refused, want it shown nowhere")
	}
}

func TestChunkKeepsRunesWhole(t *testing.T) {
	input := strings.Repeat("é", postLimit+10)
	parts := chunk(input, postLimit)
	for index, part := range parts {
		if count := utf8.RuneCountInString(part); !utf8.ValidString(part) || count > postLimit {
			t.Fatalf("part %d has %d runes, valid %v, want at most %d whole ones", index, count, utf8.ValidString(part), postLimit)
		}
	}
	if got := strings.Join(parts, ""); got != input {
		t.Fatal("rejoined chunks lost runes")
	}
}

func TestChunkPrefersToCutAtANewline(t *testing.T) {
	head, tail := strings.Repeat("a", 1500), strings.Repeat("b", 1000)
	if parts := chunk(head+"\n"+tail, postLimit); !slices.Equal(parts, []string{head, tail}) {
		t.Fatalf("got %d parts, want the text cut at its newline", len(parts))
	}
}

func TestAuthorIDReachesOnlyTheRoomOfItsGateway(t *testing.T) {
	origin := &sinkGateway{postingGateway: postingGateway{kind: "chat"}}
	other := &sinkGateway{postingGateway: postingGateway{kind: "forum"}}
	audience := New("C0", Following{Gateways: []contracts.GatewaySet{{Gateway: origin}, {Gateway: other}}})
	event := contracts.Event{Body: contracts.HumanEvent{Who: "tester", AuthorID: "42", Origin: "chat"}}
	for _, room := range audience.Rooms(Stream) {
		audience.Emit(t.Context(), room, event)
	}
	if len(origin.emitted) != 1 || eventview.Of(origin.emitted[0]).AuthorID != "42" {
		t.Fatalf("the gateway of the author received %+v, want its author id", origin.emitted)
	}
	if len(other.emitted) != 1 || eventview.Of(other.emitted[0]).AuthorID != "" {
		t.Fatalf("another gateway received %+v, want no author id", other.emitted)
	}
}
