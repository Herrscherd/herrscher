// Package eventwire names the event types that cross the session bus between the host, the bridge and the gateways. Its names are the protocol's, from package protocol of herrscher-contracts.
package eventwire

import "github.com/Herrscherd/herrscher-contracts/protocol"

// Event types carried in contracts.Event.T.
const (
	EventChunk             = protocol.EventChunk
	EventThinking          = protocol.EventThinking
	EventStatus            = protocol.EventStatus
	EventToolDone          = protocol.EventToolDone
	EventTodos             = protocol.EventTodos
	EventSubagent          = protocol.EventSubagent
	EventReset             = protocol.EventReset
	EventReply             = protocol.EventReply
	EventAbandoned         = protocol.EventAbandoned
	EventClosed            = protocol.EventClosed
	EventNotice            = protocol.EventNotice
	EventBackendNotice     = protocol.EventBackendNotice
	EventInput             = protocol.EventInput
	EventHuman             = protocol.EventHuman
	EventPaused            = protocol.EventPaused
	EventInterrupt         = protocol.EventInterrupt
	EventPick              = protocol.EventPick
	EventLanguage          = protocol.EventLanguage
	EventMenu              = protocol.EventMenu
	EventApproval          = protocol.EventApproval
	EventApprovalRisk      = protocol.EventApprovalRisk
	EventApprovalSubject   = protocol.EventApprovalSubject
	EventApprovalAsk       = protocol.EventApprovalAsk
	EventApprovalAnswer    = protocol.EventApprovalAnswer
	EventCompactNow        = protocol.EventCompactNow
	EventCompactionStarted = protocol.EventCompactionStarted
	EventCompactionDone    = protocol.EventCompactionDone
	EventCompactionFailed  = protocol.EventCompactionFailed
	EventGap               = protocol.EventGap
	EventCaughtUp          = protocol.EventCaughtUp
)

// Values of a gap, caught_up or closed event on the events socket.
const (
	GapExpired      = protocol.GapExpired
	GapDropped      = protocol.GapDropped
	CaughtUpIdle    = protocol.CaughtUpIdle
	CaughtUpRunning = protocol.CaughtUpRunning
	CaughtUpEmpty   = protocol.CaughtUpEmpty
	ClosedRenamed   = protocol.ClosedRenamed
)

// Reasons a compaction failed that carry no notice code.
const (
	CompactReasonBridgeGone             = protocol.CompactReasonBridgeGone
	CompactReasonNoCompactorFactory     = protocol.CompactReasonNoCompactorFactory
	CompactReasonNilCompactor           = protocol.CompactReasonNilCompactor
	CompactReasonNoCompactorPlugin      = protocol.CompactReasonNoCompactorPlugin
	CompactReasonNoHistoryPort          = protocol.CompactReasonNoHistoryPort
	CompactReasonHistoryTimeout         = protocol.CompactReasonHistoryTimeout
	CompactReasonCompactionTimeout      = protocol.CompactReasonCompactionTimeout
	CompactReasonTurnQueueFull          = protocol.CompactReasonTurnQueueFull
	CompactReasonTurnQueueFullAfterSend = protocol.CompactReasonTurnQueueFullAfterSend
	CompactReasonDemuxStopped           = protocol.CompactReasonDemuxStopped
	CompactReasonHistoryTooLarge        = protocol.CompactReasonHistoryTooLarge
	CompactReasonTooManyEdits           = protocol.CompactReasonTooManyEdits
	CompactReasonUnknown                = protocol.CompactReasonUnknown
)
