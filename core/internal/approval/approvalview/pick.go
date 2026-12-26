package approvalview

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

const pickPrefix = "herrscher-approval:"

var (
	// ErrPickMalformed refuses a pick that names no request, or an answer nobody offers.
	ErrPickMalformed = localized.NewSentinel(clitext.HostFaultApprovalPickMalformed, "approval pick is malformed")
	// ErrPickNotOwned refuses a pick made in a session for the request of another one.
	ErrPickNotOwned = localized.NewSentinel(clitext.HostFaultApprovalNotOwned, "approval belongs to another session")
)

func scopeWord(scope approvaldesk.Scope) string {
	switch scope {
	case approvaldesk.Once:
		return approval.Allow.String()
	case approvaldesk.ForSession:
		return "allow-session"
	case approvaldesk.Always:
		return "allow-always"
	case approvaldesk.Refused:
		return approval.Deny.String()
	}
	return ""
}

func scopeNamed(word string) (approvaldesk.Scope, bool) {
	for _, scope := range approvaldesk.Scopes() {
		if scopeWord(scope) == word {
			return scope, true
		}
	}
	return 0, false
}

// Pick is the value that a menu sends back when a person answers requestID with scope.
func Pick(requestID string, scope approvaldesk.Scope) string {
	return pickPrefix + requestID + ":" + scopeWord(scope)
}

// Choices returns the answers a person is offered for a request. A request that hides its subject can not be allowed for good.
func Choices(requestID string, request approval.Request) []contracts.Choice {
	scopes := approvaldesk.Scopes()
	choices := make([]contracts.Choice, 0, len(scopes))
	for _, scope := range scopes {
		if scope == approvaldesk.Always && Hides(request) {
			continue
		}
		choices = append(choices, contracts.Choice{Label: scopeLabel(scope, request), Value: Pick(requestID, scope)})
	}
	return choices
}

func scopeLabel(scope approvaldesk.Scope, request approval.Request) string {
	word := scopeWord(scope)
	if scope != approvaldesk.Always {
		return word
	}
	rule, ok := approval.RuleFor(request.Tool, request.Subject)
	if !ok {
		return word
	}
	return word + " " + rule.Tool + "(" + rule.Pattern + ")"
}

// IsPick reports whether the value of a menu answers a request, well formed or not.
func IsPick(value string) bool {
	return strings.HasPrefix(value, pickPrefix)
}

// ParsePick reads the value of a menu. A person may add a reason after the answer.
func ParsePick(value string) (string, approvaldesk.Answer, bool) {
	rest, prefixed := strings.CutPrefix(value, pickPrefix)
	requestID, verdict, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", approvaldesk.Answer{}, false
	}
	word, reason, _ := strings.Cut(verdict, ":")
	scope, known := scopeNamed(word)
	if !known {
		return "", approvaldesk.Answer{}, false
	}
	return requestID, approvaldesk.Answer{Scope: scope, Reason: strings.TrimSpace(reason)}, true
}

// AnswerPick gives desk the answer that a person picked in session. It returns false when the value answers no request.
func AnswerPick(messages *clitext.Messages, desk *approvaldesk.Desk, session, value string, remote bool) (bool, error) {
	if !IsPick(value) {
		return false, nil
	}
	requestID, answer, ok := ParsePick(value)
	if !ok {
		return false, clitext.RefuseNamed(messages, ErrPickMalformed, clitext.ApprovalPickMalformed, contracts.CodeApprovalPickMalformed, session)
	}
	if waiting, found := desk.Find(requestID); found && waiting.Session != session {
		return false, clitext.RefuseNamed(messages, ErrPickNotOwned, clitext.ApprovalPickNotOwned, contracts.CodeApprovalPickNotOwned, session)
	}
	answer.Remote = remote
	if !desk.Settle(requestID, answer) {
		return false, NotWaiting(messages, requestID)
	}
	return true, nil
}

// RemoteOrigin reports whether the call came from outside this machine's own local or session principals, which is a remote origin for the grants count.
func RemoteOrigin(ctx context.Context) bool {
	caller := authz.PrincipalFrom(ctx)
	return caller.ID != "" && caller.ID != authz.LocalPrincipal && caller.Session == "" && !strings.HasPrefix(caller.ID, authz.SessionPrefix) && !caller.OnlyClaimed()
}

// NotWaiting refuses the answer to a request that waits no more.
func NotWaiting(messages *clitext.Messages, requestID string) error {
	return clitext.Refuse(messages, clitext.Refusal{
		Key:    clitext.ApprovalRequestNotWaiting,
		Params: clitext.Params{clitext.ParamRequest: requestID},
		Notice: contracts.Notice{Code: contracts.CodeRequestNotWaiting, Args: []contracts.Arg{contracts.Text(clitext.ParamRequest, requestID)}},
	})
}
