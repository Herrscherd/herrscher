package agent

const memoryBudgetFile = "memory-budget"

// MemoryBudget caps the memory recall of an agent's sessions each turn, in
// estimated tokens, from <home>/memory-budget. A zero field leaves the recall
// unbounded, and a missing file leaves it unbounded.
type MemoryBudget struct {
	RecallTokens int `json:"recallTokens"`
}

// MemoryBudget reads the memory budget of the named agent. It returns the zero
// budget when the agent has no directory or no memory-budget file, and a
// *BudgetError when the directory is a broken link or the file exists but
// is unreadable, has unknown fields, trailing data or a negative cap.
func (s *Store) MemoryBudget(name string) (MemoryBudget, error) {
	return readBudget(BudgetMemory, s.root, name, memoryBudgetFile, parseMemoryBudget)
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
