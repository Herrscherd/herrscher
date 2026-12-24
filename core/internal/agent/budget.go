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

var (
	errNegativeBudget = errors.New("token caps must not be negative")
	errTrailingData   = errors.New("data after the budget object")
)

// BudgetSkills and BudgetMemory name the budget a BudgetError belongs to.
const (
	BudgetSkills BudgetKind = iota + 1
	BudgetMemory
)

// BudgetKind names the budget a BudgetError belongs to.
type BudgetKind uint8

func (k BudgetKind) String() string {
	switch k {
	case BudgetSkills:
		return "skills"
	case BudgetMemory:
		return "memory"
	default:
		return unknownName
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

func readBudget[T any](kind BudgetKind, root, name, file string, parse func([]byte) (T, error)) (T, error) {
	var zero T
	if !validateName(name) {
		return zero, &InvalidNameError{Name: name}
	}
	if absent, err := budgetDirectoryAbsent(root); absent || err != nil {
		return zero, budgetDirectoryError(kind, name, err)
	}
	home := filepath.Join(root, name)
	if absent, err := budgetDirectoryAbsent(home); absent || err != nil {
		return zero, budgetDirectoryError(kind, name, err)
	}
	data, err := readBudgetFile(home, file)
	if errors.Is(err, fs.ErrNotExist) && fileAbsent(filepath.Join(home, file)) {
		return zero, nil
	}
	if err != nil {
		return zero, &BudgetError{Kind: kind, Name: name, Err: err}
	}
	budget, err := parse(data)
	if err != nil {
		return zero, &BudgetError{Kind: kind, Name: name, Err: err}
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

func budgetDirectoryError(kind BudgetKind, name string, err error) error {
	if err == nil {
		return nil
	}
	return &BudgetError{Kind: kind, Name: name, Directory: true, Err: err}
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
