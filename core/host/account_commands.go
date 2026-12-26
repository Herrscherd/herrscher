package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/accounts/accountcmd"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/usage"
)

func accountRuns(needs accountcmd.Needs) TerminalRuns {
	return TerminalRuns{
		TerminalKey(nsAccount, verbList):    needs.ListRun,
		TerminalKey(nsAccount, verbDefault): needs.DefaultRun,
		TerminalKey(nsAccount, verbLabel):   needs.LabelRun,
		TerminalKey(nsAccount, verbRemove):  needs.RemoveRun,
	}
}

// AccountNeeds is what the account commands of the terminal and of the daemon work with.
func AccountNeeds(messages *clitext.Messages, lang func() i18n.Language, reporter *usage.Reporter) accountcmd.Needs {
	return accountcmd.Needs{
		Messages: messages,
		Lang:     lang,
		Facts:    knownAccountFacts(reporter),
		Store: func() (accounts.Store, error) {
			return accountStore(messages, BackendRequest{})
		},
		Run: accounts.OSRunner,
		Users: func(vendor string, name contracts.ProfileName, isDefault bool) ([]string, error) {
			return ProfileUsers(messages, vendor, string(name), isDefault)
		},
		Resuming: func(vendor string) ([]string, error) {
			return ResumingSessions(messages, vendor)
		},
	}
}
