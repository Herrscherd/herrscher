package audience

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const postLimit = 2000

// Emit shows an event in a room. It reports false, and shows nothing, when the
// gateway of the room no longer follows the session. A room without a gateway
// has nothing to show: it is not a refusal.
func (a *Audience) Emit(ctx context.Context, room Room, event contracts.Event) bool {
	if a.Released(room.Kind()) || !a.Open(room.Kind()) {
		return false
	}
	conversation := a.Conversation(room)
	event = shownTo(room, event)
	switch sink := room.Gateway.(type) {
	case nil:
	case gateway.RoutedEventSink:
		sink.EmitTo(conversation, event)
	case gateway.EventSink:
		sink.Emit(event)
	default:
		postReply(ctx, room.Gateway, conversation, event)
	}
	return true
}

func shownTo(room Room, event contracts.Event) contracts.Event {
	human, isHuman := event.Body.(contracts.HumanEvent)
	if !isHuman || room.Kind() == human.Origin {
		return event
	}
	human.AuthorID = ""
	event.Body = human
	return event
}

func postReply(ctx context.Context, chatGateway gateway.Gateway, conversation contracts.Conversation, event contracts.Event) {
	reply, isReply := finalReply(event)
	if !isReply {
		return
	}
	for _, part := range chunk(reply.Text, postLimit) {
		_, postErr := chatGateway.Post(ctx, conversation, part)
		obs.LogCleanup(postErr)
	}
}

func chunk(text string, limit int) []string {
	var parts []string
	runes := []rune(text)
	for len(runes) > limit {
		cut := cutAtNewline(runes, limit)
		parts = append(parts, string(runes[:cut]))
		runes = runes[cut:]
		if runes[0] == '\n' {
			runes = runes[1:]
		}
	}
	if len(runes) > 0 {
		parts = append(parts, string(runes))
	}
	return parts
}

func cutAtNewline(runes []rune, limit int) int {
	for index := limit - 1; index > limit/2; index-- {
		if runes[index] == '\n' {
			return index
		}
	}
	return limit
}
