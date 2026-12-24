package host

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
)

const approvalPickPrefix = "herrscher-approval:"

func scopeWord(scope approvaldesk.Scope) string {
	switch scope {
	case approvaldesk.Once:
		return verbAllow
	case approvaldesk.ForSession:
		return "allow-session"
	case approvaldesk.Always:
		return "allow-always"
	case approvaldesk.Refused:
		return verbDeny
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

func approvalChoices(approvalID string, req approval.Request) []contracts.Choice {
	scopes := approvaldesk.Scopes()
	choices := make([]contracts.Choice, 0, len(scopes))
	for _, scope := range scopes {
		if scope == approvaldesk.Always && hidesSubject(req) {
			continue
		}
		choices = append(choices, contracts.Choice{Label: scopeLabel(scope, req), Value: approvalPickPrefix + approvalID + ":" + scopeWord(scope)})
	}
	return choices
}

func scopeLabel(scope approvaldesk.Scope, req approval.Request) string {
	word := scopeWord(scope)
	if scope != approvaldesk.Always || hidesSubject(req) {
		return word
	}
	rule, ok := approval.RuleFor(req.Tool, req.Subject)
	if !ok {
		return word
	}
	return word + " " + rule.Tool + "(" + rule.Pattern + ")"
}

func parseApprovalPick(value string) (string, approvaldesk.Answer, bool) {
	rest, prefixed := strings.CutPrefix(value, approvalPickPrefix)
	approvalID, verdict, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", approvaldesk.Answer{}, false
	}
	word, reason, _ := strings.Cut(verdict, ":")
	scope, known := scopeNamed(word)
	if !known {
		return "", approvaldesk.Answer{}, false
	}
	return approvalID, approvaldesk.Answer{Scope: scope, Reason: strings.TrimSpace(reason)}, true
}

func approvalPickMalformed(value string) bool {
	if !strings.HasPrefix(value, approvalPickPrefix) {
		return false
	}
	_, _, ok := parseApprovalPick(value)
	return !ok
}

func approvalPickNotOwned(approvals *approvaldesk.Desk, session, value string) bool {
	approvalID, _, ok := parseApprovalPick(value)
	return ok && ownedByAnother(approvals, approvalID, session)
}

func ownedByAnother(approvals *approvaldesk.Desk, approvalID, session string) bool {
	waiting, found := approvals.Find(approvalID)
	return found && waiting.Session != session
}

func answerApprovalPick(messages *clitext.Messages, approvals *approvaldesk.Desk, session, value string) (bool, error) {
	if !strings.HasPrefix(value, approvalPickPrefix) {
		return false, nil
	}
	approvalID, answer, ok := parseApprovalPick(value)
	if !ok {
		return false, errApprovalPickMalformed
	}
	if ownedByAnother(approvals, approvalID, session) {
		return false, nil
	}
	if !approvals.Settle(approvalID, answer) {
		return false, approvecmd.NotWaiting(messages, approvalID)
	}
	return true, nil
}
