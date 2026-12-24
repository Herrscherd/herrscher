package host

import (
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/localized"
)

const subjectMaxLen = 200

func approvalTroubleReporter(messages *clitext.Messages, lang languageSource, warn io.Writer) func(approvaldesk.Trouble) {
	return func(trouble approvaldesk.Trouble) {
		params := displayedRequestParams(trouble.Request)
		switch trouble.Problem {
		case approvaldesk.NoJudge:
			warnTo(messages, warn, lang(), clitext.ApprovalSmartNoModel, params)
		case approvaldesk.JudgeFailed:
			warnToCaused(messages, warn, lang(), trouble.Err, clitext.ApprovalSmartRateFailed, params)
		case approvaldesk.WaitShortened:
			warnTo(messages, warn, lang(), clitext.ApproveWaitTruncated, map[string]any{clitext.ParamWait: trouble.Wait.String(), clitext.ParamBound: trouble.Bound.Round(time.Second).String()})
		case approvaldesk.GrantNotCounted:
			warnTo(messages, warn, lang(), clitext.ApprovalLedgerFailed, map[string]any{"Error": trouble.Err.Error()})
		case approvaldesk.SessionStopped:
			params[clitext.ParamSession] = trouble.Session
			warnTo(messages, warn, lang(), clitext.ApprovalSessionNotRunning, params)
		case approvaldesk.SubjectHidden:
			warnTo(messages, warn, lang(), clitext.ApprovalSecretNotRuled, params)
		case approvaldesk.SubjectInexact:
			warnTo(messages, warn, lang(), clitext.ApprovalNoExactSubject, params)
		case approvaldesk.RuleNotKept:
			params["Rule"] = trouble.Rule.String()
			warnToCaused(messages, warn, lang(), trouble.Err, clitext.ApprovalRuleNotSaved, params)
		}
	}
}

func approvalDenialText(messages *clitext.Messages, lang languageSource, denial approvaldesk.Denial, request string) string {
	params := map[string]any{clitext.ParamRequest: request}
	switch denial.Cause {
	case approvaldesk.ByPolicy:
		return messages.CausedText(lang(), nil, clitext.ApprovalPolicyDenied, params)
	case approvaldesk.ByPlanMode:
		return messages.CausedText(lang(), nil, clitext.ApprovalPlanMode, params)
	case approvaldesk.ByPerson:
		var reason error
		if denial.Reason != "" {
			reason = localized.CauseError(denial.Reason)
		}
		return messages.CausedText(lang(), reason, clitext.ApprovalDenied, params)
	case approvaldesk.ByTimeout:
		params[clitext.ParamWait] = humanWait(denial.Wait)
		return messages.CausedText(lang(), nil, clitext.ApprovalTimeout, params)
	case approvaldesk.ByEndOfTurn:
		return messages.CausedText(lang(), nil, clitext.ApprovalEnded, params)
	case approvaldesk.ByFullDesk:
		params["Limit"] = denial.Limit
		return messages.CausedText(lang(), nil, clitext.ApprovalFleetFull, params)
	case approvaldesk.ByFullSession:
		params[clitext.ParamSession] = denial.Session
		params["Limit"] = denial.Limit
		return messages.CausedText(lang(), nil, clitext.ApprovalSessionFull, params)
	}
	return ""
}

func humanWait(wait time.Duration) string {
	if wait < time.Second {
		return strconv.FormatInt(wait.Milliseconds(), 10) + "ms"
	}
	rest := wait.Round(time.Second)
	if rest < time.Minute {
		return strconv.FormatInt(int64(rest/time.Second), 10) + "s"
	}
	var out strings.Builder
	for _, unit := range []struct {
		size   time.Duration
		symbol string
	}{{time.Hour, "h"}, {time.Minute, "m"}, {time.Second, "s"}} {
		if count := rest / unit.size; count > 0 {
			out.WriteString(strconv.FormatInt(int64(count), 10) + unit.symbol)
			rest %= unit.size
		}
	}
	return out.String()
}

func hidesSubject(req approval.Request) bool {
	return req.Subject != "" && displayedSubject(req) != req.Subject
}

func describeRequest(req approval.Request) string {
	return describeSubject(req.Tool, req.Subject)
}

func displayedRequest(req approval.Request) string {
	return describeSubject(req.Tool, displayedSubject(req))
}

func describeSubject(tool, subject string) string {
	if subject == "" {
		return tool
	}
	return tool + "(" + clip(subject) + ")"
}

func requestParams(req approval.Request) map[string]any {
	return map[string]any{clitext.ParamRequest: describeRequest(req)}
}

func displayedRequestParams(req approval.Request) map[string]any {
	return map[string]any{clitext.ParamRequest: displayedRequest(req)}
}

func clip(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")
	runes := []rune(text)
	if len(runes) > subjectMaxLen {
		return string(runes[:subjectMaxLen]) + "…"
	}
	return string(runes)
}
