package eventsocket

import (
	"encoding/json"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/outbox"
)

func frameLine(stamped protocol.EventFrame) ([]byte, error) {
	stamped.Protocol = protocol.Version
	payload, err := json.Marshal(stamped)
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}

func forWire(event contracts.Event) (contracts.Event, bool) {
	if event.T != outbox.EventFiles {
		return event, true
	}
	value, err := outbox.WireValue(event.Value)
	if err != nil {
		slog.Warn("outbound files not published, frame unreadable", "err", err)
		return event, false
	}
	event.Value = value
	return event, true
}
