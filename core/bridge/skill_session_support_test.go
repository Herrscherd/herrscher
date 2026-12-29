package bridge

import (
	"errors"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/skills"
)

var (
	errBudgetFile   = errors.New("bad")
	errBudgetLookup = errors.New("lookup failed")
)

func openTestSkills(dir string, extra []string, projected string) SkillEngine {
	return skills.NewEngine(skills.SessionRoots(dir, extra, projected))
}

func testSkills() Skills {
	return Skills{Open: openTestSkills, ProjectLearned: skills.ProjectLearned}
}

func testSkillSession(log *slog.Logger, engine backend.Backend, dir string) *skillSession {
	return newSkillSession(log, engine, dir, Budgets{}, testSkills())
}

func budgetedSkillSession(engine backend.Backend, dir string, read func() (SkillBudget, error)) *skillSession {
	return newSkillSession(testLogger(), engine, dir, Budgets{Agent: "alpha", Skills: read}, testSkills())
}

func unusableBudget(kind budgetKind) error {
	return &budgetError{kind: kind, agent: "alpha", err: &BudgetFileError{Err: errBudgetFile}}
}

func recallBudget(tokens int) Budgets {
	return Budgets{Agent: "ada", Memory: func() (int, error) { return tokens, nil }}
}

func budgetsWithoutLookup() Budgets {
	return Budgets{
		Agent:  "alpha",
		Skills: func() (SkillBudget, error) { return SkillBudget{}, errBudgetLookup },
		Memory: func() (int, error) { return 0, errBudgetLookup },
	}
}
