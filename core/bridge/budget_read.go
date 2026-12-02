package bridge

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type budgetReadError struct {
	kind agent.BudgetKind
	err  error
}

func (e *budgetReadError) Error() string {
	return e.err.Error()
}

func (e *budgetReadError) Unwrap() error {
	return e.err
}

func (e *budgetReadError) key() string {
	if e.kind == agent.BudgetSkills {
		return "skills.budget.unreadable"
	}
	return "memory.budget.unreadable"
}

func asBudgetReadError(kind agent.BudgetKind, err error) error {
	if err == nil {
		return nil
	}
	if broken, ok := errors.AsType[*agent.BudgetError](err); ok && broken != nil {
		return err
	}
	return &budgetReadError{kind: kind, err: err}
}

func isBudgetReadError(err error, kind agent.BudgetKind) bool {
	read, ok := errors.AsType[*budgetReadError](err)
	return ok && read.kind == kind
}

func isBudgetError(err error, kind agent.BudgetKind) bool {
	broken, ok := errors.AsType[*agent.BudgetError](err)
	return ok && broken.Kind == kind
}
