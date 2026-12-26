package approvecmd

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

const flagGiven = "true"

// AllowOperands reads the request an `approve allow` names, and how far its answer reaches.
func AllowOperands(input contracts.Input) (string, approvaldesk.Scope, error) {
	operands := append([]string{}, input.Rest...)
	if requestID := input.Get(paramID); requestID != "" {
		operands = append([]string{requestID}, operands...)
	}
	var scopes []approvaldesk.Scope
	for _, flag := range []struct {
		name  string
		scope approvaldesk.Scope
	}{{paramSession, approvaldesk.ForSession}, {paramAlways, approvaldesk.Always}} {
		value := input.Get(flag.name)
		if value == "" {
			continue
		}
		scopes = append(scopes, flag.scope)
		if value != flagGiven {
			operands = append(operands, value)
		}
	}
	if len(scopes) > 1 {
		return "", 0, ErrScopeConflict
	}
	if len(operands) == 0 {
		return "", 0, ErrRequestMissing
	}
	scope := approvaldesk.Once
	if len(scopes) == 1 {
		scope = scopes[0]
	}
	return operands[0], scope, nil
}

func (c commands) allow(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	requestID, scope, err := AllowOperands(input)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.settle(ctx, requestID, approvaldesk.Answer{Scope: scope, Remote: approvalview.RemoteOrigin(ctx)}, clitext.HostApproveAllowed)
}

func (c commands) deny(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	requestID := cli.FirstOperand(input.Get(paramID), input.Rest)
	if requestID == "" {
		return contracts.Result{}, ErrRequestMissing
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

func (c commands) ask(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	session := strings.TrimSpace(input.Get(paramSession))
	if !c.Sessions.Authenticated(session, authz.CallerToken(ctx)) {
		return contracts.Result{}, clitext.RefuseNamed(c.Messages, ErrAskUnauthenticated, clitext.ApproveAskUnauthenticated, contracts.CodeApproveAskUnauthenticated, session)
	}
	decision, reason := c.Ask(ctx, session, approval.Request{Tool: strings.TrimSpace(input.Get(paramTool)), Subject: input.Get(paramSubject)})
	payload, err := json.Marshal(decided{Decision: decision.String(), Reason: reason})
	return contracts.DataResult(string(payload)), err
}
