package approvalhook

import (
	"context"
	"crypto/rand"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/approvalsock"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func (h *Hook) askSocket(ctx context.Context, socket string, called payload) error {
	request := called.request()
	bounded, cancel := context.WithTimeout(ctx, h.needs.AnswerWait)
	defer cancel()
	answer, err := approvalsock.Ask(bounded, socket, contracts.ApprovalRequest{ID: rand.Text(), Tool: request.Tool, Subject: request.Subject})
	switch {
	case err != nil:
		return h.refuseUnanswered(ctx, bounded, socketFailureKey(err))
	case answer.Refusal != "":
		return h.refuse(refusalKey(answer.Refusal), nil)
	case answer.Allowed():
		return h.decide(verdict{Decision: allowed, Reason: answer.Reason}, called)
	case answer.Reason == "":
		return h.refuse(clitext.ApprovalDenialWithoutReason, nil)
	}
	return h.decide(verdict{Decision: denied, Reason: answer.Reason}, called)
}

func socketFailureKey(err error) clitext.Key {
	switch {
	case errors.Is(err, approvalsock.ErrAnswerMismatch):
		return clitext.HookApprovalAnswerMismatch
	case errors.Is(err, contracts.ErrInvalidDecision):
		return clitext.HookApprovalAnswerInvalid
	case errors.Is(err, approvalsock.ErrForeignPeer):
		return clitext.HookApprovalForeignPeer
	case errors.Is(err, approvalsock.ErrRequestTooLarge):
		return clitext.HookApprovalRequestTooLarge
	case errors.Is(err, approvalsock.ErrUnreadableAnswer):
		return clitext.HookApprovalAnswerUnreadable
	case errors.Is(err, approvalsock.ErrProtocolMismatch):
		return clitext.HookApprovalProtocolMismatch
	}
	return clitext.HookApprovalSocketFailed
}

func refusalKey(refusal contracts.ApprovalRefusal) clitext.Key {
	switch refusal {
	case contracts.RefusalInvalid:
		return clitext.ApprovalRefusalInvalid
	case contracts.RefusalTooLarge:
		return clitext.ApprovalRefusalTooLarge
	case contracts.RefusalTooMany:
		return clitext.ApprovalRefusalTooMany
	case contracts.RefusalNoAsker:
		return clitext.ApprovalRefusalNoAsker
	case contracts.RefusalCancelled:
		return clitext.ApprovalRefusalCancelled
	case contracts.RefusalDeadline:
		return clitext.ApprovalRefusalDeadline
	case contracts.RefusalStreamClosed:
		return clitext.ApprovalRefusalStreamClosed
	case contracts.RefusalSendFailed:
		return clitext.ApprovalRefusalSendFailed
	case contracts.RefusalUnclassified:
		return clitext.ApprovalRefusalUnclassified
	}
	return clitext.ApprovalRefusalUnknown
}
