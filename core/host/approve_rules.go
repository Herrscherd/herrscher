package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func ruleBookOf(store *state.State) *approval.RuleBook {
	return approval.NewRuleBook(store, configuredLockedRules)
}

func configuredLockedRules() []string {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return nil
	}
	return cfg.LockedRules()
}

func standingPolicy(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, session string) approval.Policy {
	policy, unreadable := ruleBookOf(store).Policy(session)
	for _, rule := range unreadable {
		warnLiveCaused(messages, warn, lang, rule.Cause, unreadableRuleWarning(rule.Origin), map[string]any{clitext.ParamRule: rule.Rule})
	}
	return policy
}

func unreadableRuleWarning(origin approval.Origin) clitext.Key {
	if origin == approval.OriginLocked {
		return clitext.WarnApprovalsLockedRule
	}
	return clitext.WarnApprovalsStateRule
}

func approveRulesRun(messages *clitext.Messages, lang languageSource, book *approval.RuleBook) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		session := cli.FirstOperand(input.Get(paramSession), input.Rest)
		if session == "" {
			session = authz.PrincipalFrom(ctx).Session
		}
		if session == "" {
			return contracts.DataResult(ruleListOf(book.Standing())), nil
		}
		own, err := book.OfSession(session)
		if err != nil {
			return contracts.Result{}, ruleRefusal(messages, lang(), err)
		}
		return contracts.DataResult(ruleListOf(own)), nil
	}
}

func approveRuleRun(messages *clitext.Messages, lang languageSource, store *state.State) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		scope := strings.TrimSpace(input.Get(paramSession))
		if caller := authz.PrincipalFrom(ctx).Session; caller != "" {
			if scope == "" {
				scope = caller
			}
			if !inSubtreeOf(store, caller, scope) {
				return contracts.Result{}, &accessDeniedError{Reason: fmt.Sprintf("herrscher: `approve rule` names session %q, and you are session %q. A session reaches itself and the sessions it delegated, nothing else.", scope, caller)}
			}
		}
		removal, raw := ruleArgs(input)
		if noRuleNamed(removal, raw) {
			return contracts.Result{}, errApproveRuleUsesRules
		}
		change := ruleChange{session: scope, removal: removal, addition: raw}
		rule, err := change.apply(ruleBookOf(store))
		if err != nil {
			return contracts.Result{}, ruleRefusal(messages, lang(), err)
		}
		return contracts.DataResult(messages.For(lang()).Text(change.confirmation(), clitext.Params{clitext.ParamRule: rule.String(), clitext.ParamName: scope})), nil
	}
}

type ruleChange struct {
	session  string
	removal  string
	addition string
}

func (c ruleChange) apply(book *approval.RuleBook) (approval.Rule, error) {
	switch {
	case c.removal != "" && c.session != "":
		return book.RemoveFromSession(c.session, c.removal)
	case c.removal != "":
		return book.Remove(c.removal)
	case c.session != "":
		return book.AddToSession(c.session, c.addition)
	}
	return book.Add(c.addition)
}

func (c ruleChange) confirmation() clitext.Key {
	switch {
	case c.removal != "":
		return clitext.HostApproveRuleRemoved
	case c.session != "":
		return clitext.HostApproveRuleSessionAdded
	}
	return clitext.HostApproveRuleAdded
}

func ruleRefusal(messages *clitext.Messages, lang i18n.Language, err error) error {
	if locked, ok := errors.AsType[*approval.LockedRuleError](err); ok {
		return messages.Failure(lang, err, clitext.HostFaultApproveRuleLocked, clitext.Printable(clitext.Params{clitext.ParamRule: locked.Rule}))
	}
	if unknown, ok := errors.AsType[*approval.UnknownRuleError](err); ok {
		return messages.Failure(lang, err, clitext.HostFaultApproveRuleUnknown, clitext.Printable(clitext.Params{clitext.ParamRule: unknown.Rule}))
	}
	if unknown, ok := errors.AsType[*approval.UnknownSessionError](err); ok {
		return &NotFoundError{Kind: kindSession, Name: unknown.Session}
	}
	return err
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

func (views ruleList) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(views) == 0 {
		return messages.For(lang).Text(clitext.HostApproveRuleNone, nil), nil
	}
	texts := make([]string, 0, len(views))
	for _, view := range views {
		texts = append(texts, view.Rule)
	}
	return "- " + strings.Join(texts, "\n- "), nil
}
