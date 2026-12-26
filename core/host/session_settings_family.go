package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func sessionSettingsCommands(sessions *sessionTable, lang languageSource, store *state.State, needs sessioncmd.LifecycleNeeds, accounts *account.Desk, budgets *budget.Budget) ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	choices := sessioncmd.AccountNeeds{Messages: sessions.messages, Language: lang, Accounts: accounts}
	preferences := sessioncmd.PreferenceNeeds{Messages: sessions.messages, Language: lang, Preferences: sessionstore.Preferences{Store: store}}
	commands := []contracts.Command{
		sessioncmd.Lang(name, preferences),
		sessioncmd.SetCompact(name, preferences),
		sessioncmd.Accounts(name, choices),
		sessioncmd.SetAccount(name, choices),
		sessioncmd.Title(name, preferences),
		sessioncmd.SetBudget(name, sessioncmd.BudgetNeeds{Messages: sessions.messages, Language: lang, Budgets: budgets}),
	}
	managed, err := sessioncmd.SettingCommands(needs)
	if err != nil {
		return nil, err
	}
	commands = append(commands, managed...)
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}
