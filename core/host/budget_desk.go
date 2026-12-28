package host

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func newSessionBudget(store *state.State, sessions *sessionTable, spending sessionstore.Spending, log *slog.Logger) *budget.Budget {
	return budget.New(budget.Needs{
		Sessions: sessionstore.Budgets{Store: store, Writes: sessions.persists},
		Ledger:   spending,
		Resume:   sessions.ResumeParkedTurn,
		Log:      log,
	})
}

func budgetGateOf(budgets *budget.Budget) budgetGate {
	if budgets == nil {
		return noBudgetGate{}
	}
	return budgets
}

func withinParentBudget(budgets *budget.Budget, caller string, input contracts.Input) error {
	if budgets == nil {
		return nil
	}
	change, err := sessioncmd.BudgetChange(input)
	if err != nil {
		return err
	}
	refused := budgets.WithinParent(input.Get(paramName), change)
	above, found := errors.AsType[*budget.AboveParentError](refused)
	if !found {
		return refused
	}
	return admission.DeniedBecause(&capAboveParentError{caller: caller, asked: input.Get(string(above.Cap)), above: above})
}

type capAboveParentError struct {
	caller string
	asked  string
	above  *budget.AboveParentError
}

func (e *capAboveParentError) Error() string {
	return fmt.Sprintf(
		"herrscher: session %q may not set %s of %q to %s: its parent %q is capped at %s, and a session never goes above its parent.",
		e.caller, e.above.Cap, e.above.Session, e.asked, e.above.Parent, e.ceiling(),
	)
}

func (e *capAboveParentError) Unwrap() error {
	return e.above
}

func (e *capAboveParentError) MessageKey() clitext.Key {
	return clitext.HostFaultCapAboveParent
}

func (e *capAboveParentError) MessageParams() map[string]any {
	return map[string]any{
		clitext.ParamOwnSession: e.caller,
		clitext.ParamCap:        string(e.above.Cap),
		clitext.ParamSession:    e.above.Session,
		clitext.ParamValue:      e.asked,
		clitext.ParamParent:     e.above.Parent,
		clitext.ParamLimit:      e.ceiling(),
	}
}

func (e *capAboveParentError) ceiling() string {
	return strconv.FormatFloat(e.above.Ceiling, 'f', -1, 64)
}
