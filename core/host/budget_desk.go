package host

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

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
	return &admission.DeniedError{Reason: fmt.Sprintf(
		"herrscher: session %q may not set %s of %q to %s: its parent %q is capped at %s, and a session never goes above its parent.",
		caller, above.Cap, above.Session, input.Get(string(above.Cap)), above.Parent, strconv.FormatFloat(above.Ceiling, 'f', -1, 64),
	)}
}
