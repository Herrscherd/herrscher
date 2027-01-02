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

// RecallSettings are the memory recall limits of a turn: Items is how many memories it recalls and Tokens the budget of its memory block. A zero field leaves that limit unset.
type RecallSettings struct {
	Items  int
	Tokens int
}

// Budgets reads the token budgets of the session's agent and the recall settings of the host. The bridge reads them on every turn, so an edit applies from the next turn on. A nil reader leaves its part unbounded.
type Budgets struct {
	Agent  string
	Skills func() (SkillBudget, error)
	Memory func() (int, error)
	Recall func() (RecallSettings, error)
}

// RecallFileError is a recall settings file that cannot be read or used. Path names the file.
type RecallFileError struct {
	Path string
	Err  error
}

func (e *RecallFileError) Error() string { return e.Err.Error() }

func (e *RecallFileError) Unwrap() error { return e.Err }

type recallFloorError struct {
	Cap     int
	Minimum int
}

func (e *recallFloorError) Error() string {
	return fmt.Sprintf("memory recall budget of the host caps recall at %d tokens, under the %d tokens of its cut notice", e.Cap, e.Minimum)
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

func (b Budgets) recallReader(messages *bridgeMessages) func() (RecallSettings, error) {
	if b.Memory == nil && b.Recall == nil {
		return nil
	}
	floor := memoryNoticeFloor(messages)
	return func() (RecallSettings, error) {
		host, err := b.hostRecall(floor)
		if err != nil {
			return RecallSettings{}, err
		}
		agentTokens, err := b.agentRecall(floor)
		if err != nil {
			return RecallSettings{}, err
		}
		if agentTokens > 0 {
			host.Tokens = agentTokens
		}
		return host, nil
	}
}

func (b Budgets) agentRecall(floor int) (int, error) {
	if b.Memory == nil {
		return 0, nil
	}
	recall, err := b.Memory()
	if err != nil {
		return 0, &budgetError{kind: memoryBudget, agent: b.Agent, err: err}
	}
	if recall > 0 && recall < floor {
		return 0, &memoryBudgetFloorError{Agent: b.Agent, Cap: recall, Minimum: floor}
	}
	return recall, nil
}

func (b Budgets) hostRecall(floor int) (RecallSettings, error) {
	if b.Recall == nil {
		return RecallSettings{}, nil
	}
	settings, err := b.Recall()
	if err != nil {
		return RecallSettings{}, asRecallFileError(err)
	}
	if settings.Tokens > 0 && settings.Tokens < floor {
		return RecallSettings{}, &recallFloorError{Cap: settings.Tokens, Minimum: floor}
	}
	return settings, nil
}

func asRecallFileError(err error) error {
	if _, ok := errors.AsType[*RecallFileError](err); ok {
		return err
	}
	return &RecallFileError{Err: err}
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
	if _, ok := errors.AsType[*memoryBudgetFloorError](err); ok {
		return true
	}
	if _, ok := errors.AsType[*RecallFileError](err); ok {
		return true
	}
	_, ok := errors.AsType[*recallFloorError](err)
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
	if file, ok := errors.AsType[*RecallFileError](err); ok {
		return messages.renderCaused(lang, "memory.recall.settings.unreadable", map[string]any{"Path": file.Path}, budgetCause(file.Err))
	}
	if floor, ok := errors.AsType[*recallFloorError](err); ok {
		return messages.render(lang, "memory.recall.settings.floor", map[string]any{"Cap": floor.Cap, "Minimum": floor.Minimum})
	}
	return err.Error()
}
