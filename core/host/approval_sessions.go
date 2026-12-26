package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

type approvalSessions struct {
	sessions *sessionTable
}

func (a approvalSessions) Agreed(session string, request approval.Request) bool {
	agreements := a.sessions.agreementsOf(session)
	return agreements != nil && agreements.Agreed(request)
}

func (a approvalSessions) Agree(session string, request approval.Request) bool {
	agreements := a.sessions.agreementsOf(session)
	if agreements == nil {
		return false
	}
	agreements.Agree(request)
	return true
}

func (a approvalSessions) Risk(session string, request approval.Request) (approval.Risk, bool) {
	agreements := a.sessions.agreementsOf(session)
	if agreements == nil {
		return 0, false
	}
	return agreements.Risk(request)
}

func (a approvalSessions) RecordRisk(session string, request approval.Request, risk approval.Risk) {
	if agreements := a.sessions.agreementsOf(session); agreements != nil {
		agreements.RecordRisk(request, risk)
	}
}

func (a approvalSessions) Audience(session string) approvaldesk.Audience {
	driver := a.sessions.Asking(session)
	return approvalAudience{sessions: a.sessions, session: session, driver: driver, agreements: a.sessions.agreements.of(driver)}
}

type approvalAudience struct {
	sessions   *sessionTable
	session    string
	driver     *live.Session
	agreements *approvaldesk.Memory
}

func (a approvalAudience) Show(ctx context.Context, waiting approvaldesk.Waiting) {
	if a.driver == nil {
		return
	}
	asked := approvalview.Asked{ID: waiting.ID, Request: waiting.Request, Deadline: waiting.Deadline}
	if a.agreements != nil {
		if risk, rated := a.agreements.Risk(waiting.Request); rated {
			asked.Risk = &risk
		}
	}
	prompterOf(a.driver).AskApproval(ctx, asked)
}

func (a approvalAudience) Remind(ctx context.Context, id string) {
	a.sessions.remindApproval(ctx, a.session, id)
}

func (a approvalAudience) Close(requestID string, outcome approvaldesk.Outcome) {
	if a.driver != nil {
		prompterOf(a.driver).Publish(approvalview.ClosedEvent(requestID, outcome))
	}
}
