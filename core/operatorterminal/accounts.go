package operatorterminal

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/accounts/accountcmd"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accountview"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
	"github.com/Herrscherd/herrscher/core/usage"
)

func accountRuns(needs accountcmd.Needs) terminalcmd.Runs {
	return terminalcmd.Runs{
		terminalcmd.Key(terminalcmd.FamilyAccount, terminalcmd.VerbList):    needs.ListRun,
		terminalcmd.Key(terminalcmd.FamilyAccount, terminalcmd.VerbDefault): needs.DefaultRun,
		terminalcmd.Key(terminalcmd.FamilyAccount, terminalcmd.VerbLabel):   needs.LabelRun,
		terminalcmd.Key(terminalcmd.FamilyAccount, terminalcmd.VerbRemove):  needs.RemoveRun,
	}
}

// AccountNeeds is what the account commands of the terminal and of the daemon work with.
func AccountNeeds(messages *clitext.Messages, lang func() i18n.Language, reporter *usage.Reporter) accountcmd.Needs {
	return accountcmd.Needs{
		Messages: messages,
		Lang:     lang,
		Facts:    usagefeed.KnownFacts(reporter),
		Store: func() (accounts.Store, error) {
			return accounts.Open(messages, "")
		},
		Run: accounts.OSRunner,
		Users: func(vendor string, name contracts.ProfileName, isDefault bool) ([]string, error) {
			return sessionNames(messages, func(sessions []state.Session) []string {
				return accountview.ProfileUsers(sessions, vendor, string(name), isDefault)
			})
		},
		Resuming: func(vendor string) ([]string, error) {
			return sessionNames(messages, func(sessions []state.Session) []string {
				return accountview.ResumingUnderDefault(sessions, vendor)
			})
		},
	}
}

func sessionNames(messages *clitext.Messages, pick func([]state.Session) []string) ([]string, error) {
	persisted, err := state.ReadState(statedir.DefaultStatePath())
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.SessionRead, nil)
	}
	return pick(persisted.SnapshotSessions()), nil
}
