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
	"github.com/Herrscherd/herrscher/core/declare"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func approveListVerb(cliMessages *clitext.Messages, lang languageSource, hostState *state.State, approvals *approvalTable, sessions *sessionTable) contracts.Cmd {
	return declare.Cmd(contracts.New(nsApprove, "list").Reads().
		Help(clitext.CmdHelpApproveList).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			visible := func(string) bool { return true }
			if caller := principalOf(ctx).Session; caller != "" {
				visible = func(session string) bool { return inSubtreeOf(hostState, caller, session) }
			}
			pending := slices.DeleteFunc(pendingApprovals(approvals), func(entry PendingApproval) bool { return !visible(entry.Session) })
			pending = append(pending, accessPendingEntries(ctx, hostState, sessions, time.Now())...)
			return cli.Data(listApprovals(cliMessages, lang(), pending, input.JSON))
		}))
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
		fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostApproveRow, clitext.Params{clitext.ParamID: p.ID, clitext.ParamSession: p.Session, clitext.ParamTool: p.Tool, clitext.ParamSubject: p.Subject, clitext.ParamAge: p.Age.String()})))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func approveAllowVerb(cliMessages *clitext.Messages, lang languageSource, approvals *approvalTable, store *state.State, sessions *sessionTable) contracts.Cmd {
	return declare.Cmd(contracts.New(nsApprove, verbAllow).Access(nsApprove, contracts.LevelAdmin).
		Help(clitext.CmdHelpApproveAllow).
		ValueParam("id", clitext.CmdParamApproveAllowID, false).
		Param(paramSession, clitext.CmdParamApproveAllowSession, false).
		Param("always", clitext.CmdParamApproveAllowAlways, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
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
		}))
}

func approveDenyVerb(cliMessages *clitext.Messages, lang languageSource, approvals *approvalTable, store *state.State, sessions *sessionTable) contracts.Cmd {
	return declare.Cmd(contracts.New(nsApprove, verbDeny).Access(nsApprove, contracts.LevelAdmin).
		Help(clitext.CmdHelpApproveDeny).
		ValueParam("id", clitext.CmdParamApproveAllowID, false).
		ValueParam(paramReason, clitext.CmdParamApproveDenyReason, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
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
		}))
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
