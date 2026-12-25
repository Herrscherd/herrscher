package approvalview

import (
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/localized"
)

// DenialText tells an agent why the call it described was refused.
func DenialText(messages *clitext.Messages, lang i18n.Language, denial approvaldesk.Denial, described string) string {
	params := clitext.Params{clitext.ParamRequest: described}
	switch denial.Cause {
	case approvaldesk.ByPolicy:
		return messages.CausedText(lang, nil, clitext.ApprovalPolicyDenied, params)
	case approvaldesk.ByPlanMode:
		return messages.CausedText(lang, nil, clitext.ApprovalPlanMode, params)
	case approvaldesk.ByPerson:
		var reason error
		if denial.Reason != "" {
			reason = localized.CauseError(denial.Reason)
		}
		return messages.CausedText(lang, reason, clitext.ApprovalDenied, params)
	case approvaldesk.ByTimeout:
		params[clitext.ParamWait] = humanWait(denial.Wait)
		return messages.CausedText(lang, nil, clitext.ApprovalTimeout, params)
	case approvaldesk.ByEndOfTurn:
		return messages.CausedText(lang, nil, clitext.ApprovalEnded, params)
	case approvaldesk.ByFullDesk:
		params[clitext.ParamLimit] = denial.Limit
		return messages.CausedText(lang, nil, clitext.ApprovalFleetFull, params)
	case approvaldesk.ByFullSession:
		params[clitext.ParamSession] = denial.Session
		params[clitext.ParamLimit] = denial.Limit
		return messages.CausedText(lang, nil, clitext.ApprovalSessionFull, params)
	}
	return ""
}

// TroubleText warns the operator of what went wrong around a request, without its secrets.
func TroubleText(messages *clitext.Messages, lang i18n.Language, trouble approvaldesk.Trouble) string {
	params := clitext.Params{clitext.ParamRequest: Masked(trouble.Request)}
	switch trouble.Problem {
	case approvaldesk.NoJudge:
		return messages.For(lang).Text(clitext.ApprovalSmartNoModel, params)
	case approvaldesk.JudgeFailed:
		return messages.CausedText(lang, trouble.Err, clitext.ApprovalSmartRateFailed, params)
	case approvaldesk.WaitShortened:
		return messages.For(lang).Text(clitext.ApproveWaitTruncated, clitext.Params{clitext.ParamWait: trouble.Wait.String(), clitext.ParamBound: trouble.Bound.Round(time.Second).String()})
	case approvaldesk.GrantNotCounted:
		return messages.For(lang).Text(clitext.ApprovalLedgerFailed, clitext.Params{clitext.ParamError: trouble.Err.Error()})
	case approvaldesk.SessionStopped:
		params[clitext.ParamSession] = trouble.Session
		return messages.For(lang).Text(clitext.ApprovalSessionNotRunning, params)
	case approvaldesk.SubjectHidden:
		return messages.For(lang).Text(clitext.ApprovalSecretNotRuled, params)
	case approvaldesk.SubjectInexact:
		return messages.For(lang).Text(clitext.ApprovalNoExactSubject, params)
	case approvaldesk.RuleNotKept:
		params[clitext.ParamRule] = trouble.Rule.String()
		return messages.CausedText(lang, trouble.Err, clitext.ApprovalRuleNotSaved, params)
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
