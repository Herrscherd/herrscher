package approvalview

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

// Asked is a request as it is announced. Risk is nil when no model rated it.
type Asked struct {
	ID       string
	Request  approval.Request
	Risk     *approval.Risk
	Deadline time.Time
}

// StreamEvents announces a request to whoever follows the session: the secrets of its subject are masked.
func (a Asked) StreamEvents() []contracts.Event {
	return a.events(streamed(a.Request))
}

// AnswererEvents announces a request to the people who may answer it.
func (a Asked) AnswererEvents() []contracts.Event {
	return a.events(Describe(a.Request))
}

func (a Asked) events(subject string) []contracts.Event {
	events := []contracts.Event{{T: eventwire.EventApproval, Value: a.ID, Text: DeadlineText(a.Deadline)}}
	if a.Risk != nil {
		events = append(events, contracts.Event{T: eventwire.EventApprovalRisk, Value: a.ID, Text: a.Risk.String()})
	}
	return append(events, contracts.Event{T: eventwire.EventApprovalSubject, Value: a.ID, Text: subject})
}

// DeadlineText writes a deadline the way the approval events carry it.
func DeadlineText(deadline time.Time) string {
	return deadline.UTC().Truncate(time.Second).Format(time.RFC3339)
}

// ClosedEvent tells that the request id no longer waits, and why.
func ClosedEvent(id string, outcome approvaldesk.Outcome) contracts.Event {
	return contracts.Event{T: eventwire.EventApprovalAnswered, Value: id, Text: outcomeWord(outcome)}
}

func outcomeWord(outcome approvaldesk.Outcome) string {
	switch outcome {
	case approvaldesk.Allowed:
		return protocol.ApprovalOutcomeAllow
	case approvaldesk.Denied:
		return protocol.ApprovalOutcomeDeny
	case approvaldesk.Expired:
		return protocol.ApprovalOutcomeExpired
	case approvaldesk.Ended:
		return protocol.ApprovalOutcomeEnded
	}
	return ""
}
