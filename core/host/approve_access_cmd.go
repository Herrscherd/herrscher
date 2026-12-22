package host

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func approveListRun(cliMessages *clitext.Messages, lang languageSource, hostState *state.State, approvals *approvalTable, sessions *sessionTable, tree approval.Tree) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		pending := slices.DeleteFunc(pendingApprovals(approvals, sessions), func(entry PendingApproval) bool {
			return !toolApprovalListed(ctx, hostState, approvals, tree, entry)
		})
		pending = append(pending, accessEntriesWhere(sessions, time.Now(), func(question *accessQuestion) bool {
			return accessQuestionListed(ctx, hostState, question)
		})...)
		return cli.Data(listApprovals(cliMessages, lang(), pending, input.JSON))
	}
}

func toolApprovalListed(ctx context.Context, store *state.State, approvals *approvalTable, tree approval.Tree, entry PendingApproval) bool {
	if listedForCaller(ctx, store, authz.ListApprovalsVerb, entry.Session) {
		return true
	}
	request, found := approvals.requestOf(entry.ID)
	return found && mayAnswer(ctx) && approvalAnswerable(ctx, store, tree, request)
}

func accessQuestionListed(ctx context.Context, store *state.State, question *accessQuestion) bool {
	if listedForCaller(ctx, store, authz.ListApprovalsVerb, question.session) {
		return true
	}
	return store != nil && mayAnswer(ctx) && approvalAllowRoleOK(callerHolder(ctx)) && requireManage(ctx, store, question.connection) == nil
}

func mayAnswer(ctx context.Context) bool {
	return principalOf(ctx).Session == ""
}

func approvalAnswerable(ctx context.Context, store *state.State, tree approval.Tree, request approval.Request) bool {
	holder := callerHolder(ctx)
	return approvalAllowRoleOK(holder) && approvalAnswerRoleOK(holder, request, tree) && approvalAnswerPersonOK(holder, personOf(store, principalOf(ctx)), request)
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

func listApprovals(cliMessages *clitext.Messages, lang i18n.Language, pending []PendingApproval, asJSON bool) (string, error) {
	sort.SliceStable(pending, func(left, job int) bool {
		if pending[left].Age != pending[job].Age {
			return pending[left].Age > pending[job].Age
		}
		return pending[left].ID < pending[job].ID
	})
	if asJSON {
		body, err := json.Marshal(pending)
		return string(body), err
	}
	if len(pending) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostApproveNone, nil), nil
	}
	var body strings.Builder
	for _, p := range pending {
		fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostApproveRow, approvalRowParams(cliMessages, lang, p))))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func approvalRowParams(cliMessages *clitext.Messages, lang i18n.Language, pending PendingApproval) clitext.Params {
	return clitext.Params{
		clitext.ParamID:      pending.ID,
		clitext.ParamSession: pending.Session,
		clitext.ParamTool:    pending.Tool,
		clitext.ParamSubject: pending.Subject,
		clitext.ParamAge:     pending.Age.String(),
		clitext.ParamDue:     dueText(cliMessages, lang, pending.Deadline),
		clitext.ParamRisk:    riskText(cliMessages, lang, pending.Risk),
	}
}

func dueText(cliMessages *clitext.Messages, lang i18n.Language, deadline time.Time) string {
	return textOrError(cliMessages.Text(lang, clitext.HostApproveDue, clitext.Params{clitext.ParamDeadline: approvalDeadlineText(deadline)}))
}

func riskText(cliMessages *clitext.Messages, lang i18n.Language, risk *approval.Risk) string {
	var level clitext.Key = clitext.HostUnknown
	if risk != nil {
		level = riskLevelKey(*risk)
	}
	return textOrError(cliMessages.Text(lang, clitext.HostApproveRisk, clitext.Params{clitext.ParamLevel: textOrError(cliMessages.Text(lang, level, nil))}))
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

func approveAllowRun(cliMessages *clitext.Messages, lang languageSource, approvals *approvalTable, store *state.State, sessions *sessionTable) approveRunner {
	return func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		approvalID, scope, err := allowOperands(in)
		if err != nil {
			return contracts.Result{}, err
		}
		if isAccessQuestion(sessions, approvalID) {
			if err := answerAccessFromApprove(ctx, store, sessions, approvalID, scope); err != nil {
				return contracts.Result{}, err
			}
			return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostApproveAllowed, clitext.Params{clitext.ParamID: approvalID})), nil
		}
		if !settleApproval(approvals, approvalID, approvalAnswer{scope: scope}) {
			return contracts.Result{}, requestNotWaitingRefusal(approvals.messages, approvalID)
		}
		return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostApproveAllowed, clitext.Params{clitext.ParamID: approvalID})), nil
	}
}

func approveDenyRun(cliMessages *clitext.Messages, lang languageSource, approvals *approvalTable, store *state.State, sessions *sessionTable) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		approvalID := firstOf(input.Get("id"), input.Rest)
		if approvalID == "" {
			return contracts.Result{}, errRequestNameMissing
		}
		if isAccessQuestion(sessions, approvalID) {
			if err := answerAccessQuestion(ctx, store, sessions, approvalID, accessDeny); err != nil {
				return contracts.Result{}, err
			}
			return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostApproveDenied, clitext.Params{clitext.ParamID: approvalID})), nil
		}
		answer := approvalAnswer{scope: scopeDeny, reason: strings.TrimSpace(input.Get(paramReason))}
		if !settleApproval(approvals, approvalID, answer) {
			return contracts.Result{}, requestNotWaitingRefusal(approvals.messages, approvalID)
		}
		return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostApproveDenied, clitext.Params{clitext.ParamID: approvalID})), nil
	}
}

func isAccessQuestion(sessions *sessionTable, questionID string) bool {
	if sessions == nil || sessions.access == nil {
		return false
	}
	pending := sessions.access.has(questionID)
	return pending
}

func answerAccessFromApprove(ctx context.Context, store *state.State, sessions *sessionTable, questionID string, scope approvalScope) error {
	answer, err := accessScopeOf(scope)
	if err != nil {
		return err
	}
	return answerAccessQuestion(ctx, store, sessions, questionID, answer)
}
