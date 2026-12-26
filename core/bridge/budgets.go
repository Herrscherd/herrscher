package bridge

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// SkillBudget caps the skill text injected each turn, in estimated tokens. A zero field leaves that block unbounded.
type SkillBudget struct {
	Menu       int
	Expansions int
}

// Budgets reads the token budgets of the session's agent. The bridge reads them on every turn, so an edit applies from the next turn on. A nil reader leaves its part unbounded.
type Budgets struct {
	Agent  string
	Skills func() (SkillBudget, error)
	Memory func() (int, error)
}

// BudgetFileError is a stored budget that cannot be used, or whose directory cannot be read. A reader returns any other error when the budget could not be looked up at all.
type BudgetFileError struct {
	Directory bool
	Err       error
}

func (e *BudgetFileError) Error() string { return e.Err.Error() }

func (e *BudgetFileError) Unwrap() error { return e.Err }

type budgetKind string

const (
	skillsBudget budgetKind = "skills"
	memoryBudget budgetKind = "memory"
)

type budgetError struct {
	kind  budgetKind
	agent string
	err   error
}

func (e *budgetError) Error() string {
	if _, stored := errors.AsType[*BudgetFileError](e.err); !stored {
		return e.err.Error()
	}
	return fmt.Sprintf("agent %s %s budget: %v", e.agent, e.kind, e.err)
}

func (e *budgetError) Unwrap() error { return e.err }

func (e *budgetError) text(messages *bridgeMessages, lang i18n.Language) string {
	prefix := string(e.kind) + ".budget."
	stored, ok := errors.AsType[*BudgetFileError](e.err)
	if !ok {
		return messages.renderCaused(lang, prefix+"unreadable", nil, budgetCause(e.err))
	}
	key := prefix + "malformed"
	if stored.Directory {
		key = prefix + "directory"
	}
	return messages.renderCaused(lang, key, map[string]any{agentParam: e.agent}, budgetCause(stored.Err))
}

func budgetCause(err error) string {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		return pathErr.Err.Error()
	}
	return err.Error()
}

func (b Budgets) skillReader() func() (SkillBudget, error) {
	return func() (SkillBudget, error) {
		if b.Skills == nil {
			return SkillBudget{}, nil
		}
		budget, err := b.Skills()
		if err != nil {
			return SkillBudget{}, &budgetError{kind: skillsBudget, agent: b.Agent, err: err}
		}
		return budget, nil
	}
}

func (b Budgets) recallReader(messages *bridgeMessages) func() (int, error) {
	if b.Memory == nil {
		return nil
	}
	floor := memoryNoticeFloor(messages)
	return func() (int, error) {
		recall, err := b.Memory()
		if err != nil {
			return 0, &budgetError{kind: memoryBudget, agent: b.Agent, err: err}
		}
		if recall > 0 && recall < floor {
			return 0, &memoryBudgetFloorError{Agent: b.Agent, Cap: recall, Minimum: floor}
		}
		return recall, nil
	}
}

func budgetRefusal(skillErr, memoryErr error) error {
	if isBudgetRefusal(skillErr) {
		return skillErr
	}
	if isBudgetRefusal(memoryErr) {
		return memoryErr
	}
	return nil
}

func isBudgetRefusal(err error) bool {
	if _, ok := errors.AsType[*budgetError](err); ok {
		return true
	}
	if _, ok := errors.AsType[*skillMenuFloorError](err); ok {
		return true
	}
	_, ok := errors.AsType[*memoryBudgetFloorError](err)
	return ok
}

func budgetRefusalText(err error, messages *bridgeMessages, lang i18n.Language) string {
	if broken, ok := errors.AsType[*budgetError](err); ok {
		return broken.text(messages, lang)
	}
	if floor, ok := errors.AsType[*skillMenuFloorError](err); ok {
		return messages.render(lang, "skills.budget.floor", map[string]any{"Menu": floor.menu, "Floor": floor.floor})
	}
	if floor, ok := errors.AsType[*memoryBudgetFloorError](err); ok {
		return messages.render(lang, "memory.budget.floor", map[string]any{agentParam: floor.Agent, "Cap": floor.Cap, "Minimum": floor.Minimum})
	}
	return err.Error()
}
