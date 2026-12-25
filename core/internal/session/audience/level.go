package audience

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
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
	if isFinalReply(event) {
		return Reply
	}
	return Stream
}

func isFinalReply(event contracts.Event) bool {
	return event.T == eventwire.EventReply && event.Done
}

func admits(level string, class Class) bool {
	return level != LevelAgreements || class != Stream
}
