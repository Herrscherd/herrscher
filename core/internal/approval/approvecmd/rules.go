package approvecmd

import (
	"context"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func (c commands) rules(ctx context.Context, input command.Input) (contracts.Result, error) {
	session := cli.FirstOperand(input.Get(paramSession), input.Rest)
	if session == "" {
		session = authz.PrincipalFrom(ctx).Session
	}
	if session == "" {
		return contracts.DataResult(ruleListOf(c.Rules.Standing())), nil
	}
	own, err := c.Rules.OfSession(session)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(ruleListOf(own)), nil
}

func (c commands) rule(ctx context.Context, input command.Input) (contracts.Result, error) {
	change := ruleChangeOf(input)
	if caller := authz.PrincipalFrom(ctx).Session; caller != "" {
		if change.session == "" {
			change.session = caller
		}
		if err := c.Sessions.CheckReach(caller, change.session); err != nil {
			return contracts.Result{}, err
		}
	}
	if change.empty() {
		return contracts.Result{}, ErrNoRuleNamed
	}
	rule, err := change.apply(c.Rules)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(change.confirmation(), clitext.Params{clitext.ParamRule: rule.String(), clitext.ParamName: change.session})
}

// NamesNoRule reports whether the arguments of an `approve rule` name no rule.
func NamesNoRule(input command.Input) bool {
	return ruleChangeOf(input).empty()
}

type ruleChange struct {
	session  string
	removal  string
	addition string
}

func ruleChangeOf(input command.Input) ruleChange {
	return ruleChange{
		session:  strings.TrimSpace(input.Get(paramSession)),
		removal:  strings.TrimSpace(input.Get(paramRemove)),
		addition: cli.FirstOperand(input.Get(paramRule), input.Rest),
	}
}

func (r ruleChange) empty() bool {
	return r.removal == "" && r.addition == ""
}

func (r ruleChange) apply(book *approval.RuleBook) (approval.Rule, error) {
	switch {
	case r.removal != "" && r.session != "":
		return book.RemoveFromSession(r.session, r.removal)
	case r.removal != "":
		return book.Remove(r.removal)
	case r.session != "":
		return book.AddToSession(r.session, r.addition)
	}
	return book.Add(r.addition)
}

func (r ruleChange) confirmation() clitext.Key {
	switch {
	case r.removal != "":
		return clitext.HostApproveRuleRemoved
	case r.session != "":
		return clitext.HostApproveRuleSessionAdded
	}
	return clitext.HostApproveRuleAdded
}

type ruleView struct {
	Rule   string          `json:"rule"`
	Origin approval.Origin `json:"origin"`
	Date   string          `json:"date"`
}

type ruleList []ruleView

func ruleListOf(standing []approval.StandingRule) ruleList {
	views := make(ruleList, 0, len(standing))
	for _, stood := range standing {
		views = append(views, ruleView{Rule: stood.Rule, Origin: stood.Origin, Date: dateText(stood.Added)})
	}
	return views
}

func dateText(added time.Time) string {
	if added.IsZero() {
		return ""
	}
	return added.Format(time.RFC3339)
}

func (l ruleList) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(l) == 0 {
		return messages.For(lang).Text(clitext.HostApproveRuleNone, nil), nil
	}
	texts := make([]string, 0, len(l))
	for _, view := range l {
		texts = append(texts, view.Rule)
	}
	return "- " + strings.Join(texts, "\n- "), nil
}
