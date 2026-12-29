package eventsocket

import (
	"encoding/json"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/outbox"
)

func frameLine(stamped contracts.EventFrame) ([]byte, error) {
	stamped.Protocol = protocol.Version
	payload, err := json.Marshal(stamped)
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}

func forWire(event contracts.Event) contracts.Event {
	turn, isTurn := event.Body.(contracts.TurnFilesEvent)
	if !isTurn {
		return event
	}
	event.Body = outbox.Public(turn)
	return event
}
