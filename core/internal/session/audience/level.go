package audience

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	// LevelAll makes a gateway receive everything the session says.
	LevelAll = "all"
	// LevelAgreements makes a gateway receive final replies and approvals only.
	LevelAgreements = "agreements"
)

// Class is what an event is for a follower, which decides who receives it.
type Class int

const (
	// Stream is the live course of a turn.
	Stream Class = iota
	// Reply is the final reply of a turn.
	Reply
	// Agreement is a question the operator must answer.
	Agreement
)

// ClassOf returns the class of an event of a turn.
func ClassOf(event contracts.Event) Class {
	if _, isReply := finalReply(event); isReply {
		return Reply
	}
	return Stream
}

func finalReply(event contracts.Event) (contracts.ReplyEvent, bool) {
	reply, isReply := event.Body.(contracts.ReplyEvent)
	return reply, isReply
}

func admits(level string, class Class) bool {
	return level != LevelAgreements || class != Stream
}
