package host

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// PendingApproval is one waiting request, as an operator sees it.
type PendingApproval struct {
	ID       string         `json:"id"`
	Session  string         `json:"session"`
	Tool     string         `json:"tool"`
	Subject  string         `json:"subject"`
	Age      time.Duration  `json:"age"`
	Deadline time.Time      `json:"deadline"`
	Risk     *approval.Risk `json:"risk"`
}

func approveListRun(hostState *state.State, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access, tree approval.Tree) approveRunner {
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		now := time.Now()
		pending := make([]PendingApproval, 0)
		waiting := approvals.Waiting()
		for index := range waiting {
			if toolApprovalListed(ctx, hostState, tree, waiting[index]) {
				pending = append(pending, pendingApprovalOf(sessions, waiting[index], now))
			}
		}
		pending = append(pending, accessPending(ctx, hostState, access, now)...)
		return contracts.DataResult(approvalListing(pending)), nil
	}
}

func pendingApprovalOf(sessions *sessionTable, waiting approvaldesk.Waiting, now time.Time) PendingApproval {
	entry := PendingApproval{
		ID:       waiting.ID,
		Session:  waiting.Session,
		Tool:     waiting.Request.Tool,
		Subject:  clip(displayedSubject(waiting.Request)),
		Age:      now.Sub(waiting.Asked).Truncate(time.Second),
		Deadline: approvalDeadline(waiting.Deadline),
	}
	if risk, rated := (approvalSessions{sessions: sessions}).Risk(waiting.Session, waiting.Request); rated {
		entry.Risk = &risk
	}
	return entry
}

func toolApprovalListed(ctx context.Context, store *state.State, tree approval.Tree, waiting approvaldesk.Waiting) bool {
	return listedForCaller(ctx, store, waiting.Session) || mayAnswer(ctx) && approvalAnswerable(ctx, store, tree, waiting.Request)
}

func mayAnswer(ctx context.Context) bool {
	return authz.PrincipalFrom(ctx).Session == ""
}

func approvalAnswerable(ctx context.Context, store *state.State, tree approval.Tree, request approval.Request) bool {
	holder := callerHolder(ctx)
	return approvalAllowRoleOK(holder) && approvalAnswerRoleOK(holder, request, tree) && approvalAnswerPersonOK(holder, personOf(store, authz.PrincipalFrom(ctx)), request)
}

func approvalAllowRoleOK(holder authz.Holder) bool {
	return holder == authz.Human(authz.RoleOwner) || holder == authz.Human(authz.RoleOperator)
}

func approvalAnswerRoleOK(holder authz.Holder, request approval.Request, tree approval.Tree) bool {
	return !approval.RequiresHuman(request, tree) || holder == authz.Human(authz.RoleOwner)
}

func approvalAnswerPersonOK(holder authz.Holder, person string, request approval.Request) bool {
	return holder == authz.Human(authz.RoleOwner) || request.Person == "" || person == request.Person
}

func approvalListing(pending []PendingApproval) approvalList {
	sort.SliceStable(pending, func(left, job int) bool {
		if pending[left].Age != pending[job].Age {
			return pending[left].Age > pending[job].Age
		}
		return pending[left].ID < pending[job].ID
	})
	return approvalList(pending)
}

type approvalList []PendingApproval

func (pending approvalList) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(pending) == 0 {
		return messages.For(lang).Text(clitext.HostApproveNone, nil), nil
	}
	var body strings.Builder
	for _, p := range pending {
		fmt.Fprintln(&body, textOrError(messages.Text(lang, clitext.HostApproveRow, approvalRowParams(messages, lang, p))))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func approvalRowParams(messages *clitext.Messages, lang i18n.Language, pending PendingApproval) clitext.Params {
	return clitext.Params{
		clitext.ParamID:      pending.ID,
		clitext.ParamSession: pending.Session,
		clitext.ParamTool:    pending.Tool,
		clitext.ParamSubject: pending.Subject,
		clitext.ParamAge:     pending.Age.String(),
		clitext.ParamDue:     dueText(messages, lang, pending.Deadline),
		clitext.ParamRisk:    riskText(messages, lang, pending.Risk),
	}
}

func dueText(messages *clitext.Messages, lang i18n.Language, deadline time.Time) string {
	return textOrError(messages.Text(lang, clitext.HostApproveDue, clitext.Params{clitext.ParamDeadline: approvalDeadlineText(deadline)}))
}

func riskText(messages *clitext.Messages, lang i18n.Language, risk *approval.Risk) string {
	var level clitext.Key = clitext.HostUnknown
	if risk != nil {
		level = riskLevelKey(*risk)
	}
	return textOrError(messages.Text(lang, clitext.HostApproveRisk, clitext.Params{clitext.ParamLevel: textOrError(messages.Text(lang, level, nil))}))
}

func riskLevelKey(risk approval.Risk) clitext.Key {
	switch risk {
	case approval.RiskLow:
		return clitext.HostRiskLow
	case approval.RiskMedium:
		return clitext.HostRiskMedium
	case approval.RiskHigh:
		return clitext.HostRiskHigh
	}
	return clitext.HostUnknown
}

func approveAllowRun(messages *clitext.Messages, lang languageSource, approvals *approvaldesk.Desk, access *connection.Access) approveRunner {
	return func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		approvalID, scope, err := allowOperands(in)
		if err != nil {
			return contracts.Result{}, err
		}
		if access.Asked(approvalID) {
			if err := answerAccessFromApprove(ctx, access, approvalID, scope); err != nil {
				return contracts.Result{}, err
			}
			return contracts.DataResult(messages.For(lang()).Text(clitext.HostApproveAllowed, clitext.Params{clitext.ParamID: approvalID})), nil
		}
		if !approvals.Settle(approvalID, approvaldesk.Answer{Scope: scope}) {
			return contracts.Result{}, requestNotWaitingRefusal(messages, approvalID)
		}
		return contracts.DataResult(messages.For(lang()).Text(clitext.HostApproveAllowed, clitext.Params{clitext.ParamID: approvalID})), nil
	}
}

func approveDenyRun(messages *clitext.Messages, lang languageSource, approvals *approvaldesk.Desk, access *connection.Access) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		approvalID := cli.FirstOperand(input.Get("id"), input.Rest)
		if approvalID == "" {
			return contracts.Result{}, errRequestNameMissing
		}
		if access.Asked(approvalID) {
			if err := answerAccess(ctx, access, approvalID, connection.AnswerDeny); err != nil {
				return contracts.Result{}, err
			}
			return contracts.DataResult(messages.For(lang()).Text(clitext.HostApproveDenied, clitext.Params{clitext.ParamID: approvalID})), nil
		}
		answer := approvaldesk.Answer{Scope: approvaldesk.Refused, Reason: strings.TrimSpace(input.Get(paramReason))}
		if !approvals.Settle(approvalID, answer) {
			return contracts.Result{}, requestNotWaitingRefusal(messages, approvalID)
		}
		return contracts.DataResult(messages.For(lang()).Text(clitext.HostApproveDenied, clitext.Params{clitext.ParamID: approvalID})), nil
	}
}
