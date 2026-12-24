package agent

import (
	"math"
	"strconv"
	"strings"
)

// The caps an operator sets on the sessions of an agent.
const (
	CapMemoryRecall    Cap = "memory-recall"
	CapSkillsMenu      Cap = "skills-menu"
	CapSkillsExpansion Cap = "skills-expansion"
	CapSessionCost     Cap = "session-cost"
)

// Cap names one cap of an agent. The session cost is in dollars, the others in tokens.
type Cap string

type capWrite func() error

type capPlan func(name string, given map[Cap]string) ([]capWrite, error)

// SetCaps writes the given caps of an agent from the texts an operator gave, and leaves the others as they are. Nothing is written when one of them is refused.
func (r *Roster) SetCaps(name string, given map[Cap]string) error {
	var writes []capWrite
	for _, plan := range []capPlan{r.planMemory, r.planSkills, r.planCost} {
		planned, err := plan(name, given)
		if err != nil {
			return err
		}
		writes = append(writes, planned...)
	}
	for _, write := range writes {
		if err := write(); err != nil {
			return err
		}
	}
	return nil
}

func (r *Roster) planMemory(name string, given map[Cap]string) ([]capWrite, error) {
	var budget MemoryBudget
	changed, err := readTokens(given, CapMemoryRecall, &budget.RecallTokens)
	if err != nil || !changed {
		return nil, err
	}
	return []capWrite{func() error { return r.needs.Store.SetMemoryBudget(name, budget) }}, nil
}

func (r *Roster) planSkills(name string, given map[Cap]string) ([]capWrite, error) {
	_, menuGiven := given[CapSkillsMenu]
	_, expansionGiven := given[CapSkillsExpansion]
	if !menuGiven && !expansionGiven {
		return nil, nil
	}
	budget, err := r.needs.Store.SkillsBudget(name)
	if err != nil {
		return nil, &UnreadableError{Part: PartSkillsBudget, Name: name, Err: err}
	}
	if _, err := readTokens(given, CapSkillsMenu, &budget.MenuTokens); err != nil {
		return nil, err
	}
	if _, err := readTokens(given, CapSkillsExpansion, &budget.ExpansionTokens); err != nil {
		return nil, err
	}
	return []capWrite{func() error { return r.needs.Store.SetSkillsBudget(name, budget) }}, nil
}

func (r *Roster) planCost(name string, given map[Cap]string) ([]capWrite, error) {
	text, changed := given[CapSessionCost]
	if !changed {
		return nil, nil
	}
	dollars, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || dollars < 0 || math.IsNaN(dollars) || math.IsInf(dollars, 0) {
		return nil, &ProfileValueError{Field: string(CapSessionCost), Value: text}
	}
	return []capWrite{func() error { return r.needs.Store.SetSessionCostBudget(name, dollars) }}, nil
}

func readTokens(given map[Cap]string, limit Cap, into *int) (bool, error) {
	text, changed := given[limit]
	if !changed {
		return false, nil
	}
	tokens, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || tokens < 0 {
		return false, &ProfileValueError{Field: string(limit), Value: text}
	}
	*into = tokens
	return true, nil
}
