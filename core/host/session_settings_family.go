package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionSettingsCommands(sessions *sessionTable, lang languageSource, store *state.State, handler *manager.Handler, ends accountEndOf, budgets *budget.Budget) ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		sessionLangLeaf(name, sessions.messages, store, lang),
		sessionSetCompactLeaf(name, sessions.messages, store),
		sessionSetAccountLeaf(name, sessions.messages, lang, store, sessions, ends),
		sessionTitleLeaf(name, sessions.messages, store, lang),
		sessioncmd.SetBudget(name, sessioncmd.BudgetNeeds{Messages: sessions.messages, Language: lang, Budgets: budgets}),
	}
	managed, err := handler.SessionSettingsCommands()
	if err != nil {
		return nil, err
	}
	commands = append(commands, managed...)
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}
