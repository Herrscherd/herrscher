package agent

const skillsBudgetFile = "skills-budget"

// SkillsBudget caps the skill text of an agent's sessions each turn, in estimated
// tokens, from <home>/skills-budget. A zero field leaves that block unbounded, and
// a missing file leaves both unbounded.
type SkillsBudget struct {
	MenuTokens      int `json:"menuTokens"`
	ExpansionTokens int `json:"expansionTokens"`
}

// SkillsBudget reads the skills budget of the named agent. It returns the zero
// budget when the agent has no directory or no skills-budget file, and a
// *BudgetError when the directory is a broken link or the file exists but
// is unreadable, has unknown fields, trailing data or a negative cap.
func (s *Store) SkillsBudget(name string) (SkillsBudget, error) {
	return readBudget(BudgetSkills, s.root, name, skillsBudgetFile, parseSkillsBudget)
}

func parseSkillsBudget(data []byte) (SkillsBudget, error) {
	var budget SkillsBudget
	if err := decodeBudget(data, &budget); err != nil {
		return SkillsBudget{}, err
	}
	if budget.MenuTokens < 0 || budget.ExpansionTokens < 0 {
		return SkillsBudget{}, errNegativeBudget
	}
	return budget, nil
}
