package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

const memoryBudgetFile = "memory-budget"

// MemoryBudget caps the memory recall of an agent's sessions each turn, in
// estimated tokens, from <home>/memory-budget. A zero field leaves the recall
// unbounded, and a missing file leaves it unbounded.
type MemoryBudget struct {
	RecallTokens int `json:"recallTokens"`
}

// MemoryBudgetError reports a memory-budget file that cannot be read or does not
// parse. It names the agent so the operator knows which file to fix.
type MemoryBudgetError struct {
	Name      string
	Directory bool
	Err       error
}

func (e *MemoryBudgetError) Error() string {
	return fmt.Sprintf("agent %s memory budget: %v", e.Name, e.Err)
}

func (e *MemoryBudgetError) Unwrap() error { return e.Err }

// MemoryBudget reads the memory budget of the named agent. It returns the zero
// budget when the agent has no directory or no memory-budget file, and a
// *MemoryBudgetError when the directory is a broken link or the file exists but
// is unreadable, has unknown fields, trailing data or a negative cap.
func (s *Store) MemoryBudget(name string) (MemoryBudget, error) {
	if !validateName(name) {
		return MemoryBudget{}, &InvalidNameError{Name: name}
	}
	if absent, err := budgetDirectoryAbsent(s.root); absent || err != nil {
		return MemoryBudget{}, memoryDirectoryError(name, err)
	}
	home := filepath.Join(s.root, name)
	if absent, err := budgetDirectoryAbsent(home); absent || err != nil {
		return MemoryBudget{}, memoryDirectoryError(name, err)
	}
	data, err := readBudgetFile(home, memoryBudgetFile)
	if errors.Is(err, fs.ErrNotExist) && fileAbsent(filepath.Join(home, memoryBudgetFile)) {
		return MemoryBudget{}, nil
	}
	if err != nil {
		return MemoryBudget{}, &MemoryBudgetError{Name: name, Err: err}
	}
	budget, err := parseMemoryBudget(data)
	if err != nil {
		return MemoryBudget{}, &MemoryBudgetError{Name: name, Err: err}
	}
	return budget, nil
}

func memoryDirectoryError(name string, err error) error {
	if err == nil {
		return nil
	}
	return &MemoryBudgetError{Name: name, Directory: true, Err: err}
}

func parseMemoryBudget(data []byte) (MemoryBudget, error) {
	var budget MemoryBudget
	if err := decodeBudget(data, &budget); err != nil {
		return MemoryBudget{}, err
	}
	if budget.RecallTokens < 0 {
		return MemoryBudget{}, errNegativeBudget
	}
	return budget, nil
}
