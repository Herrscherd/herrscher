package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
)

type approvalSessions struct {
	sessions *sessionTable
}

func (a approvalSessions) Agreed(session string, request approval.Request) bool {
	driver := a.sessions.lookup(session)
	return driver != nil && driver.remembered(request)
}

func (a approvalSessions) Agree(session string, request approval.Request) bool {
	driver := a.sessions.lookup(session)
	if driver == nil {
		return false
	}
	driver.remember(request)
	return true
}

func (a approvalSessions) Risk(session string, request approval.Request) (approval.Risk, bool) {
	driver := a.sessions.lookup(session)
	if driver == nil {
		return 0, false
	}
	return driver.verdict(request)
}

func (a approvalSessions) RecordRisk(session string, request approval.Request, risk approval.Risk) {
	if driver := a.sessions.lookup(session); driver != nil {
		driver.setVerdict(request, risk)
	}
}

func (a approvalSessions) Audience(session string) approvaldesk.Audience {
	return approvalAudience{sessions: a.sessions, session: session, driver: a.sessions.approvalDriver(session)}
}

type approvalAudience struct {
	sessions *sessionTable
	session  string
	driver   *sessionDriver
}

func (a approvalAudience) Show(ctx context.Context, waiting approvaldesk.Waiting) {
	if a.driver != nil {
		a.driver.askApproval(ctx, waiting.ID, waiting.Request, waiting.Deadline)
	}
}

func (a approvalAudience) Remind(ctx context.Context, id string) {
	a.sessions.remindApproval(ctx, a.session, id)
}

func (a approvalAudience) Close(requestID string, outcome approvaldesk.Outcome) {
	if a.driver != nil {
		a.driver.publishApproval([]contracts.Event{{T: eventwire.EventApprovalAnswered, Value: requestID, Text: approvalOutcomeWord(outcome)}})
	}
}

func approvalOutcomeWord(outcome approvaldesk.Outcome) string {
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
