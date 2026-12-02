package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const skillsBudgetFile = "skills-budget"

var (
	errNegativeBudget = errors.New("token caps must not be negative")
	errTrailingData   = errors.New("data after the budget object")
)

// SkillsBudget caps the skill text of an agent's sessions each turn, in estimated
// tokens, from <home>/skills-budget. A zero field leaves that block unbounded, and
// a missing file leaves both unbounded.
type SkillsBudget struct {
	MenuTokens      int `json:"menuTokens"`
	ExpansionTokens int `json:"expansionTokens"`
}

// BudgetKind names the budget a BudgetError belongs to.
type BudgetKind uint8

const (
	BudgetSkills BudgetKind = iota + 1
	BudgetMemory
)

func (k BudgetKind) String() string {
	switch k {
	case BudgetSkills:
		return "skills"
	case BudgetMemory:
		return "memory"
	default:
		return "unknown"
	}
}

// BudgetError reports a skills-budget or memory-budget file that cannot be read or
// does not parse. It names the agent and the budget so the operator knows which file to fix.
type BudgetError struct {
	Kind      BudgetKind
	Name      string
	Directory bool
	Err       error
}

func (e *BudgetError) Error() string {
	return fmt.Sprintf("agent %s %s budget: %v", e.Name, e.Kind, e.Err)
}

func (e *BudgetError) Unwrap() error { return e.Err }

// SkillsBudget reads the skills budget of the named agent. It returns the zero
// budget when the agent has no directory or no skills-budget file, and a
// *BudgetError when the directory is a broken link or the file exists but
// is unreadable, has unknown fields, trailing data or a negative cap.
func (s *Store) SkillsBudget(name string) (SkillsBudget, error) {
	if !validateName(name) {
		return SkillsBudget{}, &InvalidNameError{Name: name}
	}
	if absent, err := budgetDirectoryAbsent(s.root); absent || err != nil {
		return SkillsBudget{}, budgetDirectoryError(name, err)
	}
	home := filepath.Join(s.root, name)
	if absent, err := budgetDirectoryAbsent(home); absent || err != nil {
		return SkillsBudget{}, budgetDirectoryError(name, err)
	}
	data, err := readBudgetFile(home, skillsBudgetFile)
	if errors.Is(err, fs.ErrNotExist) && fileAbsent(filepath.Join(home, skillsBudgetFile)) {
		return SkillsBudget{}, nil
	}
	if err != nil {
		return SkillsBudget{}, &BudgetError{Kind: BudgetSkills, Name: name, Err: err}
	}
	budget, err := parseSkillsBudget(data)
	if err != nil {
		return SkillsBudget{}, &BudgetError{Kind: BudgetSkills, Name: name, Err: err}
	}
	return budget, nil
}

func readBudgetFile(home, name string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(filepath.Join(home, name)))
}

func fileAbsent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

func budgetDirectoryAbsent(dir string) (bool, error) {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if _, err := os.Stat(dir); err != nil {
		return false, err
	}
	return false, nil
}

func budgetDirectoryError(name string, err error) error {
	if err == nil {
		return nil
	}
	return &BudgetError{Kind: BudgetSkills, Name: name, Directory: true, Err: err}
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

func decodeBudget(data []byte, budget any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(budget); err != nil {
		return err
	}
	if trailing := decoder.Decode(new(struct{})); !errors.Is(trailing, io.EOF) {
		return errTrailingData
	}
	return nil
}
