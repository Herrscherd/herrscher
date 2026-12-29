package approvecmd

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Pending is one waiting request, as an operator sees it.
type Pending struct {
	ID         string         `json:"id"`
	Session    string         `json:"session"`
	Tool       string         `json:"tool"`
	Subject    string         `json:"subject"`
	Age        time.Duration  `json:"age"`
	Deadline   time.Time      `json:"deadline"`
	Risk       *approval.Risk `json:"risk"`
	AlwaysRule string         `json:"always_rule,omitempty"`
}

func (c commands) list(ctx context.Context, _ command.Input) (contracts.Result, error) {
	now := c.Now()
	pending := make([]Pending, 0)
	waiting := c.Desk.Waiting()
	for index := range waiting {
		if c.listed(ctx, waiting[index]) {
			pending = append(pending, c.pendingOf(waiting[index], now))
		}
	}
	return contracts.DataResult(listingOf(append(pending, c.Questions.Pending(ctx, now)...))), nil
}

func (c commands) listed(ctx context.Context, waiting approvaldesk.Waiting) bool {
	if c.Sessions.Listed(ctx, waiting.Session) {
		return true
	}
	return authz.PrincipalFrom(ctx).Session == "" && c.Answerer(ctx).MayAnswer(waiting.Request, c.Tree)
}

func (c commands) pendingOf(waiting approvaldesk.Waiting, now time.Time) Pending {
	entry := Pending{
		ID:         waiting.ID,
		Session:    waiting.Session,
		Tool:       waiting.Request.Tool,
		Subject:    clitext.Excerpt(approvalview.Subject(waiting.Request)),
		Age:        now.Sub(waiting.Asked).Truncate(time.Second),
		Deadline:   waiting.Deadline,
		AlwaysRule: approvalview.AlwaysRuleOf(waiting.Request),
	}
	if risk, rated := c.Desk.RiskOf(waiting); rated {
		entry.Risk = &risk
	}
	return entry
}

type listing []Pending

func listingOf(pending []Pending) listing {
	for index := range pending {
		pending[index].Deadline = pending[index].Deadline.UTC().Truncate(time.Second)
	}
	slices.SortStableFunc(pending, func(one, other Pending) int {
		return cmp.Or(cmp.Compare(other.Age, one.Age), strings.Compare(one.ID, other.ID))
	})
	return listing(pending)
}

func (l listing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	text := messages.For(lang)
	if len(l) == 0 {
		return text.Text(clitext.HostApproveNone, nil), nil
	}
	rows := make([]string, 0, len(l))
	for index := range l {
		waiting := &l[index]
		rows = append(rows, text.Text(clitext.HostApproveRow, clitext.Params{
			clitext.ParamID:      waiting.ID,
			clitext.ParamSession: waiting.Session,
			clitext.ParamTool:    waiting.Tool,
			clitext.ParamSubject: waiting.Subject,
			clitext.ParamAge:     waiting.Age.String(),
			clitext.ParamDue:     text.Text(clitext.HostApproveDue, clitext.Params{clitext.ParamDeadline: waiting.Deadline.Format(time.RFC3339)}),
			clitext.ParamRisk:    text.Text(clitext.HostApproveRisk, clitext.Params{clitext.ParamLevel: text.Text(riskKey(waiting.Risk), nil)}),
		}))
	}
	return strings.TrimRight(strings.Join(rows, "\n"), "\n"), nil
}

func riskKey(risk *approval.Risk) clitext.Key {
	if risk == nil {
		return clitext.HostUnknown
	}
	switch *risk {
	case approval.RiskLow:
		return clitext.HostRiskLow
	case approval.RiskMedium:
		return clitext.HostRiskMedium
	case approval.RiskHigh:
		return clitext.HostRiskHigh
	}
	return clitext.HostUnknown
}

type grantedToday struct {
	Granted int `json:"granted"`
	Remote  int `json:"remote"`
}

func (c commands) granted(context.Context, command.Input) (contracts.Result, error) {
	granted, remote := c.Settings.ApprovalsOn(c.Now())
	return contracts.DataResult(grantedToday{Granted: granted, Remote: remote}), nil
}

func (today grantedToday) RenderText(*clitext.Messages, i18n.Language) (string, error) {
	return strconv.Itoa(today.Granted), nil
}
