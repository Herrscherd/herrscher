// Package probewire is the wire form of a context probe between the host and its
// bridge: the host asks how large the host blocks of the next turn would be, and
// the bridge answers with the sizes of the last turn it sent, or before its first
// turn with the blocks it would compose, without running a turn.
package probewire

import contracts "github.com/Herrscherd/herrscher-contracts"

// Event types of the probe wire.
const (
	EventProbe = "context_probe"
	EventSizes = "context_sizes"
)

// IsFrame reports whether an event type belongs to the probe wire.
func IsFrame(eventType string) bool {
	return eventType == EventProbe || eventType == EventSizes
}

// Probe encodes the request for the sizes of the next turn's host blocks.
func Probe(callID string) contracts.Event {
	return contracts.Event{T: EventProbe, Who: callID}
}

// Answer stamps answer with the call id of the request it answers, so the host
// tells it from the late answer of an abandoned call.
func Answer(request, answer contracts.Event) contracts.Event {
	answer.Who = request.Who
	return answer
}
