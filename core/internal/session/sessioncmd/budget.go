package sessioncmd

import (
	"cmp"
	"context"
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
)

const (
	verbSetBudget = "set-budget"

	decimal    = 10
	countBits  = 63
	amountBits = 64

	paramScope  = "scope"
	scopeCohort = "cohort"
)

// Budgets changes the caps of a session, or of its whole tree.
type Budgets interface {
	Set(name string, change budget.Change) error
	SetCohort(name string, change budget.Change) (int, error)
}

// BudgetNeeds is what the budget command asks of its host.
type BudgetNeeds struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Budgets  Budgets
}

// SetBudget returns the command that changes the caps of a session, under the name that name gives it.
func SetBudget(name func(verb string) command.Name, needs BudgetNeeds) command.LeafNode {
	return command.Leaf(name(verbSetBudget), contracts.EffectAdmin, func(_ context.Context, input command.Input) (contracts.Result, error) {
		return cli.Data(needs.set(input))
	}).Role(contracts.RoleOperator).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(string(budget.CostCap), clitext.CmdParamSessionSetBudgetCostCap, false).
		Param(string(budget.TokCap), clitext.CmdParamSessionSetBudgetTokCap, false).
		Param(string(budget.CohortCostCap), clitext.CmdParamSessionSetBudgetCohortCostCap, false).
		Param(string(budget.CohortTokCap), clitext.CmdParamSessionSetBudgetCohortTokCap, false).
		Param(paramScope, clitext.CmdParamSessionSetBudgetScope, false)
}

// BudgetChange reads the caps asked on the command line.
func BudgetChange(input command.Input) (budget.Change, error) {
	var change budget.Change
	unread := cmp.Or(
		readCap(input, budget.CostCap, amount, &change.Cost),
		readCap(input, budget.TokCap, count, &change.Tokens),
		readCap(input, budget.CohortCostCap, amount, &change.CohortCost),
		readCap(input, budget.CohortTokCap, count, &change.CohortTokens),
	)
	if unread != nil {
		return budget.Change{}, unread
	}
	return change, nil
}

func (n BudgetNeeds) set(input command.Input) (string, error) {
	name, given := input.Lookup(paramName)
	if !given {
		return "", errMissingName
	}
	change, err := BudgetChange(input)
	if err != nil {
		return "", err
	}
	changed, err := n.apply(name, input.Get(paramScope), change)
	if err != nil {
		return "", n.explain(err)
	}
	return n.Messages.Line(n.Language(), clitext.SessionBudgetUpdated, clitext.Params{clitext.ParamCount: changed}), nil
}

func (n BudgetNeeds) apply(name, scope string, change budget.Change) (int, error) {
	if scope == scopeCohort {
		return n.Budgets.SetCohort(name, change)
	}
	return 1, n.Budgets.Set(name, change)
}

func (n BudgetNeeds) explain(err error) error {
	if unsaved, found := errors.AsType[*budget.SaveError](err); found {
		return n.Messages.CausedFailure(i18n.English, unsaved.Cause, clitext.HostSessionBudgetPersist, clitext.Params{clitext.ParamName: unsaved.Session})
	}
	return err
}

func readCap[N float64 | uint64](input command.Input, wanted budget.Cap, read func(text string) (N, error), asked **N) error {
	raw, given := input.Lookup(string(wanted))
	if !given || raw == "" {
		return nil
	}
	value, err := read(raw)
	if err != nil {
		return &cli.InvalidValueError{Field: string(wanted), Value: raw}
	}
	*asked = &value
	return nil
}

func amount(text string) (float64, error) {
	return strconv.ParseFloat(text, amountBits)
}

func count(text string) (uint64, error) {
	return strconv.ParseUint(text, decimal, countBits)
}
