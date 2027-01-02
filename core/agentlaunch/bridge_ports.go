package agentlaunch

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/skills"
)

// Budgets reads the token budgets stored under agentsRoot for the named agent and the recall settings of the host. Without a name, the agent budgets are unbounded.
func Budgets(agentsRoot, name string, recall func() (bridge.RecallSettings, error)) bridge.Budgets {
	if name == "" {
		return bridge.Budgets{Recall: recall}
	}
	store := agent.NewStore(agentsRoot)
	return bridge.Budgets{
		Agent: name,
		Skills: func() (bridge.SkillBudget, error) {
			stored, err := SkillBudget(agentsRoot, name)
			return bridge.SkillBudget{Menu: stored.Menu, Expansions: stored.Expansions}, bridgeBudgetError(err)
		},
		Memory: func() (int, error) {
			stored, err := store.MemoryBudget(name)
			return stored.RecallTokens, bridgeBudgetError(err)
		},
		Recall: recall,
	}
}

// RecallSettings reads the recall settings of the host beside the state file at statePath, none when it is absent.
func RecallSettings(statePath string) func() (bridge.RecallSettings, error) {
	file := recallfile.SettingsBeside(statePath)
	return func() (bridge.RecallSettings, error) {
		settings, err := file.Read()
		if err != nil {
			return bridge.RecallSettings{}, recallFileError(err)
		}
		return bridge.RecallSettings{Items: settings.Items, Tokens: settings.Tokens}, nil
	}
}

func recallFileError(err error) error {
	if broken, ok := errors.AsType[*memory.SettingsError](err); ok {
		return &bridge.RecallFileError{Path: broken.Path, Err: broken.Err}
	}
	return err
}

func bridgeBudgetError(err error) error {
	if broken, ok := errors.AsType[*agent.BudgetError](err); ok {
		return &bridge.BudgetFileError{Directory: broken.Directory, Err: broken.Err}
	}
	return err
}

// Skills is what the session named session is offered in dir: the skills of the directory, those its orchestrator learned, and its library, less the ones it must not load.
func Skills(ctx context.Context, statePath, dir, session string) bridge.Skills {
	return bridge.Skills{
		Open:           openSkills,
		Hidden:         skillview.Hidden(statePath, dir, session),
		Projection:     skillview.ProjectionOf(ctx, statePath, dir, session),
		ProjectLearned: skills.ProjectLearned,
	}
}

func openSkills(dir string, extra []string, projected string) bridge.SkillEngine {
	return skills.NewEngine(skills.SessionRoots(dir, extra, projected))
}

// SkillBudget is the skill budget stored under agentsRoot for the named agent, zero without a name.
func SkillBudget(agentsRoot, name string) (skills.Budget, error) {
	if name == "" {
		return skills.Budget{}, nil
	}
	stored, err := agent.NewStore(agentsRoot).SkillsBudget(name)
	return skills.Budget{Menu: stored.MenuTokens, Expansions: stored.ExpansionTokens}, err
}
