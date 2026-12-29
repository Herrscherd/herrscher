package approvecmd

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func (c commands) allow(ctx context.Context, input command.Input) (contracts.Result, error) {
	requestID, scope, err := approvalview.AllowOperands(input)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.settle(ctx, requestID, approvaldesk.Answer{Scope: scope, Remote: approvalview.RemoteOrigin(ctx)}, clitext.HostApproveAllowed)
}

func (c commands) deny(ctx context.Context, input command.Input) (contracts.Result, error) {
	requestID := cli.FirstOperand(input.Get(paramID), input.Rest)
	if requestID == "" {
		return contracts.Result{}, approvalview.ErrRequestMissing
	}
	answer := approvaldesk.Answer{Scope: approvaldesk.Refused, Reason: strings.TrimSpace(input.Get(paramReason))}
	return c.settle(ctx, requestID, answer, clitext.HostApproveDenied)
}

func (c commands) settle(ctx context.Context, requestID string, answer approvaldesk.Answer, settled clitext.Key) (contracts.Result, error) {
	if c.Questions.Asked(requestID) {
		if err := c.Questions.Answer(ctx, requestID, answer.Scope); err != nil {
			return contracts.Result{}, err
		}
	} else if !c.Desk.Settle(requestID, answer) {
		return contracts.Result{}, approvalview.NotWaiting(c.Messages, requestID)
	}
	return c.said(settled, clitext.Params{clitext.ParamID: requestID})
}

type decided struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason,omitempty"`
}

// AskArgs is the command line that puts request to the daemon on behalf of session.
func AskArgs(session string, request approval.Request) []string {
	return slices.Concat(
		[]string{FamilyName, verbAsk},
		cli.FlagArg(paramSession, session),
		cli.FlagArg(paramTool, request.Tool),
		cli.FlagArg(paramSubject, request.Subject),
	)
}

func (c commands) ask(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := strings.TrimSpace(input.Get(paramSession))
	if !c.Sessions.Authenticated(session, authz.CallerToken(ctx)) {
		return contracts.Result{}, clitext.RefuseNamed(c.Messages, ErrAskUnauthenticated, clitext.ApproveAskUnauthenticated, contracts.CodeApproveAskUnauthenticated, session)
	}
	decision, reason := c.Ask(ctx, session, approval.Request{Tool: strings.TrimSpace(input.Get(paramTool)), Subject: input.Get(paramSubject)})
	payload, err := json.Marshal(decided{Decision: decision.String(), Reason: reason})
	return contracts.DataResult(string(payload)), err
}
